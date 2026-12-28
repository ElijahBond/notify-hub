package scheduler

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"notifyhub/internal/campaign"
	"notifyhub/internal/user"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/labstack/echo/v5"
)

func TestDeliveryAtLaunch(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := lifecyclePool(t, ctx)
	repo := campaign.NewRepository(pool)
	svc := campaign.NewService(repo)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users(name,email,password_hash) VALUES('owner','test@example.test','unused');
 INSERT INTO audiences(creator_id,name,invite_token) VALUES(1,'audience','one'),(1,'other','two');
 INSERT INTO subscribers(telegram_user_id) VALUES(101),(102),(103),(104),(105),(106);
 UPDATE subscribers SET is_blocked=true,block_status_updated_at=now(),block_status_update_id=1 WHERE id=2;
 INSERT INTO subscriptions(audience_id,subscriber_id) VALUES(1,1),(1,2),(1,3),(1,4),(2,5);
 UPDATE subscriptions SET is_active=false,unsubscribed_at=now() WHERE subscriber_id=3`)
	msg, err := campaign.NewMessage(campaign.TextType, "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	create := func(t *testing.T) *campaign.Campaign {
		t.Helper()
		c, _, err := svc.Create(ctx, 1, 1, msg, rand.Text())
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	check := func(t *testing.T, id int64, status string, want ...int64) {
		t.Helper()
		var got []int64
		var ok bool
		err := pool.QueryRow(ctx, `SELECT status=$2 AND counts_toward_daily_quota=(status='Active')
   AND (started_at IS NOT NULL)=(status='Active')
   AND NOT EXISTS(SELECT FROM delivery_tasks WHERE campaign_id=$1 AND (status<>'Pending' OR attempt_count<>0)),
   ARRAY(SELECT subscriber_id FROM delivery_tasks WHERE campaign_id=$1 ORDER BY subscriber_id)
   FROM campaigns WHERE id=$1`, id, status).Scan(&ok, &got)
		if err != nil || !ok || !slices.Equal(got, want) {
			t.Fatalf("campaign %d: want %s and tasks %v, got ok=%t tasks=%v err=%v", id, status, want, ok, got, err)
		}
	}
	for _, tc := range []struct{ name, table, condition string }{
		{"insert failure", "delivery_tasks", "subscriber_id<>2"},
		{"update failure", "campaigns", "status<>'Active'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := create(t)
			// Ограничение действует только в схеме этого теста.
			exec("ALTER TABLE " + tc.table + " ADD CONSTRAINT fail_launch CHECK (" + tc.condition + ")")
			defer exec("ALTER TABLE " + tc.table + " DROP CONSTRAINT fail_launch")
			_, err := svc.StartCampaign(ctx, 1, c.ID())
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.ConstraintName != "fail_launch" {
				t.Fatalf("expected fail_launch, got %v", err)
			}
			check(t, c.ID(), "Draft")
		})
	}
	t.Run("rescheduled after scheduler read", func(t *testing.T) {
		id := create(t).ID()
		exec(`UPDATE campaigns SET status='Scheduled',created_at=now()-interval '2 hours',scheduled_at=now()-interval '1 hour' WHERE id=$1`, id)
		stale, err := repo.GetCampaign(ctx, 1, id)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = svc.RescheduleCampaign(ctx, 1, id, time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		if _, err = repo.StartCampaign(ctx, stale); !errors.Is(err, campaign.ErrInvalidTime) {
			t.Fatal(err)
		}
		check(t, id, "Scheduled")
	})
	t.Run("HTTP launch and fixed recipients", func(t *testing.T) {
		c := create(t)
		e := echo.New()
		handler := campaign.NewHandler(svc)
		e.POST("/campaigns/:id/start", func(ec *echo.Context) error {
			ec.Set(user.CurrentUserKey, &user.CurrentUser{ID: 1})
			return handler.StartCampaign(ec)
		})
		start := func(want int) {
			t.Helper()
			w := httptest.NewRecorder()
			e.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("/campaigns/%d/start", c.ID()), nil))
			if w.Code != want {
				t.Fatalf("HTTP %d: %s", w.Code, w.Body.String())
			}
		}
		start(http.StatusOK)
		check(t, c.ID(), "Active", 1, 2, 4)
		exec("INSERT INTO subscriptions(audience_id,subscriber_id) VALUES(1,6)")
		start(http.StatusConflict)
		// Второй запрос мог прочитать Draft до фиксации первого.
		if _, err := repo.StartCampaign(ctx, *c); !errors.Is(err, campaign.ErrInvalidCampaignStatus) {
			t.Fatal(err)
		}
		check(t, c.ID(), "Active", 1, 2, 4)
	})
}
