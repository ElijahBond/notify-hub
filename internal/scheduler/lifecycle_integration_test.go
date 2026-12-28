package scheduler

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"notifyhub/internal/campaign"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Отдельная схема нужна, чтобы планировщик не видел чужих рассылок.
func lifecyclePool(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run the PostgreSQL integration test")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "lifecycle_" + strings.ToLower(rand.Text())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err = pool.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := pool.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	for _, table := range []string{"users", "audiences", "subscribers", "subscriptions", "campaigns", "delivery_tasks"} {
		if _, err = pool.Exec(ctx, "CREATE TABLE "+table+" (LIKE public."+table+" INCLUDING ALL)"); err != nil {
			t.Fatal(err)
		}
	}
	// LIKE INCLUDING ALL не переносит внешние ключи.
	if _, err = pool.Exec(ctx, `ALTER TABLE delivery_tasks
		ADD FOREIGN KEY (campaign_id) REFERENCES campaigns(id),
		ADD FOREIGN KEY (subscriber_id) REFERENCES subscribers(id)`); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestCampaignLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool := lifecyclePool(t, ctx)
	svc := campaign.NewService(campaign.NewRepository(pool))
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users(name,email,password_hash) VALUES('owner','test@example.test','unused');
		INSERT INTO audiences(creator_id,name,invite_token) VALUES(1,'with subscriber','one'),(1,'empty','two');
		INSERT INTO subscribers(telegram_user_id) VALUES(101);
		INSERT INTO subscriptions(audience_id,subscriber_id) VALUES(1,1)`)
	create := func(audience int64) int64 {
		t.Helper()
		msg, err := campaign.NewMessage(campaign.TextType, "before", "", "")
		if err != nil {
			t.Fatal(err)
		}
		c, _, err := svc.Create(ctx, 1, audience, msg, rand.Text())
		if err != nil {
			t.Fatal(err)
		}
		return c.ID()
	}
	due := func(audience int64) int64 {
		t.Helper()
		id := create(audience)
		exec(`UPDATE campaigns SET status='Scheduled',created_at=now()-interval '2 hours',
			scheduled_at=now()-interval '1 hour' WHERE id=$1`, id)
		return id
	}
	check := func(id int64, status, body string, charged bool) {
		t.Helper()
		var ok bool
		err := pool.QueryRow(ctx, `SELECT status=$2 AND message_text=$3 AND counts_toward_daily_quota=$4
			AND (SELECT count(*) FROM delivery_tasks WHERE campaign_id=$1) = CASE WHEN $4 THEN 1 ELSE 0 END
			FROM campaigns WHERE id=$1`, id, status, body, charged).Scan(&ok)
		if err != nil || !ok {
			t.Fatalf("campaign %d: want %s, %q, charged=%t, err=%v", id, status, body, charged, err)
		}
	}
	start := func(id int64) error { _, err := svc.StartCampaign(ctx, 1, id); return err }
	// Оба вызова начинаются после одного сигнала. Допустим любой порядок фиксации.
	race := func(a, b func() error) (error, error) {
		gate := make(chan struct{})
		var wg sync.WaitGroup
		var first, second error
		wg.Go(func() { <-gate; first = a() })
		wg.Go(func() { <-gate; second = b() })
		close(gate)
		wg.Wait()
		return first, second
	}
	oneWinner := func(a, b, want error) {
		t.Helper()
		if !(a == nil && errors.Is(b, want) || b == nil && errors.Is(a, want)) {
			t.Fatalf("want one success and %v, got %v / %v", want, a, b)
		}
	}
	empty := create(2)
	if err := start(empty); !errors.Is(err, campaign.ErrAudienceIsEmpty) {
		t.Fatalf("empty: %v", err)
	}
	check(empty, "Draft", "before", false)
	id := create(1)
	a, b := race(func() error { return start(id) }, func() error { return start(id) })
	oneWinner(a, b, campaign.ErrInvalidCampaignStatus)
	check(id, "Active", "before", true)
	left, right := create(1), create(1)
	a, b = race(func() error { return start(left) }, func() error { return start(right) })
	oneWinner(a, b, campaign.ErrActiveQuotaExceeded)
	if a != nil {
		left, right = right, left
	}
	check(left, "Active", "before", true)
	check(right, "Draft", "before", false)
	for _, active := range []int64{id, left} {
		if _, err := svc.CancelCampaign(ctx, 1, active); err != nil {
			t.Fatal(err)
		}
		check(active, "Cancelled", "before", true)
	}
	for range 2 {
		id = create(1)
		if err := start(id); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.CancelCampaign(ctx, 1, id); err != nil {
			t.Fatal(err)
		}
	}
	left, right = create(1), create(1)
	a, b = race(func() error { return start(left) }, func() error { return start(right) })
	oneWinner(a, b, campaign.ErrDailyQuotaExceeded)
	if a != nil {
		left, right = right, left
	}
	check(left, "Active", "before", true)
	check(right, "Draft", "before", false)
	overdue, emptyDue := due(1), due(2)
	if err := processDueCampaigns(ctx, svc); err != nil {
		t.Fatal(err)
	}
	check(overdue, "Scheduled", "before", false)
	check(emptyDue, "Completed", "before", false)
	exec("UPDATE users SET role='full' WHERE id=1")
	// Новый экземпляр читает сохранённое расписание сразу, без ожидания тика.
	restarted := campaign.NewService(campaign.NewRepository(pool))
	runCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- Start(runCtx, restarted) }()
	for {
		var active bool
		if err := pool.QueryRow(runCtx, "SELECT status='Active' FROM campaigns WHERE id=$1", overdue).Scan(&active); err != nil {
			t.Fatal(err)
		}
		if active {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("scheduler did not stop on cancellation")
	}
	check(overdue, "Active", "before", true)
	if _, err := svc.StartCampaign(ctx, 2, overdue); !errors.Is(err, campaign.ErrCampaignNotFound) {
		t.Fatalf("foreign campaign: %v", err)
	}
	if err := svc.StartScheduledCampaign(ctx, 1, overdue); !errors.Is(err, campaign.ErrInvalidCampaignStatus) {
		t.Fatal(err)
	}

	id = create(1)
	a, b = race(func() error { return start(id) }, func() error { _, err := svc.CancelCampaign(ctx, 1, id); return err })
	if a != nil && !errors.Is(a, campaign.ErrInvalidCampaignStatus) || b != nil && !errors.Is(b, campaign.ErrInvalidCampaignStatus) || a != nil && b != nil {
		t.Fatalf("start/cancel: %v / %v", a, b)
	}
	if b == nil {
		check(id, "Cancelled", "before", a == nil)
	} else {
		check(id, "Active", "before", true)
	}

	id = create(1)
	a, b = race(func() error { return start(id) }, func() error { return svc.UpdateCampaign(ctx, 1, id, "after") })
	if a != nil || b != nil && !errors.Is(b, campaign.ErrInvalidCampaignStatus) {
		t.Fatalf("start/update: %v / %v", a, b)
	}
	if b == nil {
		check(id, "Active", "after", true)
	} else {
		check(id, "Active", "before", true)
	}

	for _, op := range []string{"reschedule", "unschedule"} {
		id = due(1)
		a, b = race(func() error { return svc.StartScheduledCampaign(ctx, 1, id) }, func() error {
			if op == "unschedule" {
				_, err := svc.UnscheduleCampaign(ctx, 1, id)
				return err
			}
			_, err := svc.RescheduleCampaign(ctx, 1, id, time.Now().Add(time.Hour))
			return err
		})
		if a == nil {
			oneWinner(a, b, campaign.ErrInvalidCampaignStatus)
			check(id, "Active", "before", true)
		} else if b != nil || !(errors.Is(a, campaign.ErrInvalidCampaignStatus) || op == "reschedule" && errors.Is(a, campaign.ErrInvalidTime)) {
			t.Fatalf("start/%s: %v / %v", op, a, b)
		} else if op == "unschedule" {
			check(id, "Draft", "before", false)
		} else {
			check(id, "Scheduled", "before", false)
		}
	}
}
