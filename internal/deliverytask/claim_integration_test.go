package deliverytask

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Каждый тест работает в собственной схеме на базе с миграциями 001–011.
func claimPool(t *testing.T, n int) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "claim_" + strings.ToLower(rand.Text())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	cfg.MaxConns = 8
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err = pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	_, err = pool.Exec(ctx, `CREATE TABLE campaigns (LIKE public.campaigns INCLUDING ALL);
 CREATE TABLE delivery_tasks (LIKE public.delivery_tasks INCLUDING ALL);
 ALTER TABLE delivery_tasks ADD FOREIGN KEY (campaign_id) REFERENCES campaigns(id);
 INSERT INTO campaigns(creator_id,audience_id,idempotency_key,request_hash,status,message_type,started_at)
 VALUES(1,1,'key','hash','Active','text',now())`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO delivery_tasks(campaign_id,subscriber_id,status)
 SELECT 1,100+i,'Pending' FROM generate_series(1,$1::int) i`, n)
	if err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestClaimTask(t *testing.T) {
	pool := claimPool(t, 1)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	repo := NewRepository(pool)
	task, err := repo.ClaimTask(ctx)
	if err != nil || task == nil {
		t.Fatalf("claim: %+v, %v", task, err)
	}
	if task.id != 1 || task.campaignID != 1 || task.subscriberID != 101 || task.status != Processing ||
		task.startedAt == nil || task.attemptCount != 0 || task.attemptInProgress || task.LeaseToken == "" {
		t.Fatalf("unexpected claim: %+v", task)
	}
	var ok bool
	err = pool.QueryRow(ctx, `SELECT status='Processing' AND started_at=$1 AND lease_token::text=$2
 AND lease_until>clock_timestamp() AND attempt_count=0 AND NOT attempt_in_progress
 FROM delivery_tasks WHERE id=1`, task.startedAt, task.LeaseToken).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("claim not persisted: %v", err)
	}
	if other, err := repo.ClaimTask(ctx); err != nil || other != nil {
		t.Fatalf("expected no work: %+v, %v", other, err)
	}

	// Имитируем возврат задачи в Pending после неудачной попытки.
	_, err = pool.Exec(ctx, `UPDATE delivery_tasks SET status='Pending',attempt_count=1,lease_token=NULL,lease_until=NULL WHERE id=1`)
	if err != nil {
		t.Fatal(err)
	}
	next, err := repo.ClaimTask(ctx)
	if err != nil || next == nil || next.startedAt == nil || !next.startedAt.Equal(*task.startedAt) ||
		next.attemptCount != 1 || next.LeaseToken == "" || next.LeaseToken == task.LeaseToken {
		t.Fatalf("unexpected second claim: %+v, %v", next, err)
	}
}

func TestClaimTaskIneligibleCampaign(t *testing.T) {
	for _, tc := range []struct{ name, change string }{
		{"cancelled", "status='Cancelled',closed_at=now()"},
		{"completed", "status='Completed',closed_at=now()"},
		{"expired", "created_at=now()-interval '13 hours',started_at=now()-interval '12 hours'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := claimPool(t, 1)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			if _, err := pool.Exec(ctx, "UPDATE campaigns SET "+tc.change); err != nil {
				t.Fatal(err)
			}
			if task, err := NewRepository(pool).ClaimTask(ctx); err != nil || task != nil {
				t.Fatalf("expected no work: %+v, %v", task, err)
			}
		})
	}
}

func TestClaimTaskConcurrent(t *testing.T) {
	for _, tc := range []struct {
		name           string
		tasks, workers int
	}{
		{"single", 1, 2}, {"same campaign", 6, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := claimPool(t, tc.tasks)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			type result struct {
				task *ClaimedTask
				err  error
			}
			start := make(chan struct{})
			results := make(chan result, tc.workers)
			for range tc.workers {
				go func() {
					<-start
					task, err := NewRepository(pool).ClaimTask(ctx)
					results <- result{task, err}
				}()
			}
			close(start)
			ids := map[int64]bool{}
			tokens := map[string]bool{}
			for range tc.workers {
				r := <-results
				if r.err != nil {
					t.Error(r.err)
					continue
				}
				if r.task == nil {
					continue
				}
				if ids[r.task.id] || tokens[r.task.LeaseToken] || r.task.LeaseToken == "" {
					t.Errorf("invalid claim: %+v", r.task)
				}
				ids[r.task.id] = true
				tokens[r.task.LeaseToken] = true
			}
			if len(ids) != tc.tasks {
				t.Fatalf("claimed %d distinct tasks, want %d", len(ids), tc.tasks)
			}
		})
	}
}

func TestClaimTaskLocks(t *testing.T) {
	pool := claimPool(t, 2)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, `SELECT dt.id FROM delivery_tasks dt JOIN campaigns c ON c.id=dt.campaign_id
 WHERE dt.id=1 FOR UPDATE OF dt FOR SHARE OF c`); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool)
	if task, err := repo.ClaimTask(ctx); err != nil || task == nil || task.id != 2 {
		t.Fatalf("expected task 2: %+v, %v", task, err)
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	cancelTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer cancelTx.Rollback(context.Background())
	if _, err = cancelTx.Exec(ctx, `UPDATE campaigns SET status='Cancelled',closed_at=now() WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if task, err := repo.ClaimTask(ctx); err != nil || task != nil {
		t.Fatalf("expected no work during cancellation: %+v, %v", task, err)
	}
}

func TestClaimTaskUpdateError(t *testing.T) {
	pool := claimPool(t, 1)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, "ALTER TABLE delivery_tasks ADD CONSTRAINT fail_claim CHECK (status <> 'Processing')"); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool)
	task, err := repo.ClaimTask(ctx)
	var pgErr *pgconn.PgError
	if task != nil || !errors.As(err, &pgErr) || pgErr.ConstraintName != "fail_claim" {
		t.Fatalf("expected constraint error: %+v, %v", task, err)
	}
	if _, err = pool.Exec(ctx, "ALTER TABLE delivery_tasks DROP CONSTRAINT fail_claim"); err != nil {
		t.Fatal(err)
	}
	if task, err = repo.ClaimTask(ctx); err != nil || task == nil {
		t.Fatalf("claim after rollback: %+v, %v", task, err)
	}
}
