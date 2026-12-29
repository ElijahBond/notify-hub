package deliverytask

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func claimedAttempt(t *testing.T, ctx context.Context) (*pgxpool.Pool, *ClaimedTask) {
	t.Helper()
	pool := claimPool(t, 1)
	// У подписчика есть вторая активная подписка вне аудитории рассылки.
	_, err := pool.Exec(ctx, `CREATE TABLE subscribers (LIKE public.subscribers INCLUDING ALL);
 CREATE TABLE subscriptions (LIKE public.subscriptions INCLUDING ALL);
 INSERT INTO subscribers(id,telegram_user_id) OVERRIDING SYSTEM VALUE VALUES (101,123);
 INSERT INTO subscriptions(subscriber_id,audience_id) VALUES (101,1),(101,2)`)
	if err != nil {
		t.Fatal(err)
	}
	task, err := NewRepository(pool).ClaimTask(ctx)
	if err != nil || task == nil {
		t.Fatalf("claim: %+v, %v", task, err)
	}
	return pool, task
}

func checkAttempt(t *testing.T, ctx context.Context, pool *pgxpool.Pool, want int) {
	t.Helper()
	var count int
	var started bool
	err := pool.QueryRow(ctx, `SELECT attempt_count,attempt_in_progress FROM delivery_tasks WHERE id=1`).Scan(&count, &started)
	if err != nil || count != want || started != (want == 1) {
		t.Fatalf("count=%d started=%t err=%v, want %d attempts", count, started, err, want)
	}
}

func TestStartAttemptRejected(t *testing.T) {
	for _, tc := range []struct{ name, change string }{
		{"cancelled", "UPDATE campaigns SET status='Cancelled',closed_at=now()"},
		{"deadline", "UPDATE campaigns SET created_at=now()-interval '13 hours',started_at=now()-interval '12 hours'"},
		{"unsubscribed", "UPDATE subscriptions SET is_active=false,unsubscribed_at=now() WHERE audience_id=1"},
		{"blocked", "UPDATE subscribers SET is_blocked=true,block_status_updated_at=now(),block_status_update_id=1"},
		{"stale token", "UPDATE delivery_tasks SET lease_token=gen_random_uuid()"},
		{"expired lease", "UPDATE delivery_tasks SET lease_until=now()"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			pool, task := claimedAttempt(t, ctx)
			if _, err := pool.Exec(ctx, tc.change); err != nil {
				t.Fatal(err)
			}
			if _, err := NewRepository(pool).StartAttempt(ctx, task); !errors.Is(err, ErrAttemptNotAllowed) {
				t.Fatalf("expected ErrAttemptNotAllowed, got %v", err)
			}
			checkAttempt(t, ctx, pool, 0)
		})
	}
}

func TestStartAttemptOnce(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	pool, task := claimedAttempt(t, ctx)
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		copyTask := *task
		go func() {
			<-start
			updated, err := NewRepository(pool).StartAttempt(ctx, &copyTask)
			if err == nil && (updated == nil || updated.attemptCount != 1 || !updated.attemptInProgress) {
				err = errors.New("successful attempt returned inconsistent state")
			}
			results <- err
		}()
	}
	close(start)
	var successes, denied int
	for range 2 {
		switch err := <-results; {
		case err == nil:
			successes++
		case errors.Is(err, ErrAttemptNotAllowed):
			denied++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if successes != 1 || denied != 1 {
		t.Fatalf("success=%d denied=%d", successes, denied)
	}
	if _, err := NewRepository(pool).StartAttempt(ctx, task); !errors.Is(err, ErrAttemptNotAllowed) {
		t.Fatalf("repeat: %v", err)
	}
	checkAttempt(t, ctx, pool, 1)
}

func TestStartAttemptCommitFailure(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	pool, task := claimedAttempt(t, ctx)
	// Отложенный внешний ключ пропускает UPDATE, но отклоняет COMMIT.
	_, err := pool.Exec(ctx, `CREATE TABLE allowed_counts (n integer PRIMARY KEY);
 INSERT INTO allowed_counts VALUES (0);
 ALTER TABLE delivery_tasks ADD CONSTRAINT check_count_at_commit
 FOREIGN KEY (attempt_count) REFERENCES allowed_counts(n) DEFERRABLE INITIALLY DEFERRED`)
	if err != nil {
		t.Fatal(err)
	}
	before := *task
	got, err := NewRepository(pool).StartAttempt(ctx, task)
	var pgErr *pgconn.PgError
	if got != nil || !errors.As(err, &pgErr) || pgErr.ConstraintName != "check_count_at_commit" {
		t.Fatalf("expected commit failure, got %+v, %v", got, err)
	}
	checkAttempt(t, ctx, pool, 0)
	if *task != before {
		t.Fatalf("after rollback: DB count=0 started=false, Go count=%d started=%t", task.attemptCount, task.attemptInProgress)
	}
}
