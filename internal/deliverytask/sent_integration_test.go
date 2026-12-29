package deliverytask

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestRepositoryMarkSent(t *testing.T) {
	for _, tc := range []struct{ name, setup string }{
		{"valid", ""},
		{"before attempt", ""},
		{"expired", "UPDATE delivery_tasks SET lease_until=now()"},
		{"replaced", "UPDATE delivery_tasks SET lease_token=gen_random_uuid()"},
		{"write failure", "ALTER TABLE delivery_tasks ADD CONSTRAINT reject_sent CHECK(status <> 'Sent')"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			pool, task := claimedAttempt(t, ctx)
			repo := NewRepository(pool)
			if tc.name != "before attempt" {
				if _, err := repo.StartAttempt(ctx, task); err != nil {
					t.Fatal(err)
				}
			}
			if tc.setup != "" {
				if _, err := pool.Exec(ctx, tc.setup); err != nil {
					t.Fatal(err)
				}
			}
			before := *task
			snapshot := func() string {
				t.Helper()
				var row string
				if err := pool.QueryRow(ctx, "SELECT row_to_json(dt)::text FROM delivery_tasks dt WHERE id=$1", before.id).Scan(&row); err != nil {
					t.Fatal(err)
				}
				return row
			}
			original := snapshot()
			err := repo.MarkSent(ctx, task)
			if *task != before {
				t.Errorf("MarkSent changed its input: before=%+v after=%+v", before, *task)
			}
			switch tc.name {
			case "replaced", "before attempt":
				if !errors.Is(err, ErrLeaseLost) {
					t.Fatalf("expected ErrLeaseLost, got %v", err)
				}
			case "write failure":
				var pgErr *pgconn.PgError
				if !errors.As(err, &pgErr) || pgErr.ConstraintName != "reject_sent" {
					t.Fatalf("expected reject_sent, got %v", err)
				}
			default:
				if err != nil {
					t.Fatal(err)
				}
				var finished time.Time
				err = pool.QueryRow(ctx, `SELECT finished_at FROM delivery_tasks WHERE id=$1 AND status='Sent'
 AND lease_token IS NULL AND lease_until IS NULL AND NOT attempt_in_progress AND attempt_count=1`, task.id).Scan(&finished)
				if err != nil {
					t.Fatal(err)
				}
				if finished.Before(*before.startedAt) {
					t.Fatal("finished_at precedes started_at")
				}
				sent := snapshot()
				replay := before
				if err := repo.MarkSent(ctx, &replay); !errors.Is(err, ErrLeaseLost) {
					t.Fatalf("repeat: expected ErrLeaseLost, got %v", err)
				}
				if replay != before || snapshot() != sent {
					t.Fatal("repeat changed the argument or persisted result")
				}
				return
			}
			if snapshot() != original {
				t.Fatal("rejected MarkSent changed the database row")
			}
		})
	}
}
