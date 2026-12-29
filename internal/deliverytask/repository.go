package deliverytask

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) ClaimTask(ctx context.Context) (*ClaimedTask, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("claim task/start tx:%w", err)
	}
	defer tx.Rollback(ctx)

	sql := `SELECT dt.id 
			FROM delivery_tasks dt
			JOIN campaigns c ON c.id = dt.campaign_id
			WHERE 
				dt.status = 'Pending' 
				AND c.status = 'Active'
				AND clock_timestamp() < c.started_at + INTERVAL '12 hours'
			ORDER BY id
			LIMIT 1 
			FOR UPDATE OF dt SKIP LOCKED
			FOR SHARE OF c SKIP LOCKED;`

	var taskID int64
	if err = tx.QueryRow(ctx, sql).Scan(&taskID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("claim task/select task:%w", err)
	}

	sqlProcessing := `UPDATE delivery_tasks AS dt
					SET status = 'Processing',
						lease_token = gen_random_uuid(),
						lease_until = clock_timestamp() + INTERVAL '30 seconds',
						started_at = COALESCE(dt.started_at, clock_timestamp())
					FROM campaigns AS c
					WHERE dt.campaign_id = c.id
						AND dt.id = $1 
						AND clock_timestamp() < c.started_at + INTERVAL '12 hours'
						AND c.status = 'Active'
						RETURNING dt.id, dt.campaign_id, dt.subscriber_id, dt.status, dt.attempt_count, 
						dt.started_at, dt.lease_token, dt.attempt_in_progress;`

	var task ClaimedTask
	err = tx.QueryRow(ctx, sqlProcessing, taskID).Scan(
		&task.id,
		&task.campaignID,
		&task.subscriberID,
		&task.status,
		&task.attemptCount,
		&task.startedAt,
		&task.LeaseToken,
		&task.attemptInProgress,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("claim task/query claiming:%w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("claim task/tx commit:%w", err)
	}

	return &task, nil
}

func (r *Repository) StartAttempt(ctx context.Context, task *ClaimedTask) (*ClaimedTask, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin transaction start attempt for %d: %w", task.id, err)
	}
	defer tx.Rollback(ctx)

	sql := `SELECT 1
			FROM delivery_tasks AS dt
			JOIN campaigns c ON c.id = dt.campaign_id 
			JOIN subscribers sub ON sub.id = dt.subscriber_id
			JOIN subscriptions subs ON subs.subscriber_id = dt.subscriber_id AND subs.audience_id = c.audience_id
			WHERE 
				dt.status = 'Processing'
				AND dt.id = $1
				AND dt.lease_token = $2
				AND dt.attempt_in_progress = FALSE
				AND dt.lease_until > clock_timestamp()
				AND sub.is_blocked = FALSE
				AND subs.is_active = TRUE
				AND c.status = 'Active'
				AND clock_timestamp() < c.started_at + INTERVAL '12 hours'
			FOR SHARE OF c, sub, subs
			FOR UPDATE OF dt;`

	if err := tx.QueryRow(ctx, sql, task.id, task.LeaseToken).Scan(nil); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrAttemptNotAllowed
		}
		return nil, fmt.Errorf("check conditions for starting task %d: %w", task.id, err)
	}

	sqlIncrease := `UPDATE delivery_tasks AS dt
					SET attempt_count = attempt_count + 1,
						attempt_in_progress = TRUE
					FROM campaigns AS c
					WHERE 
						dt.campaign_id = c.id
						AND dt.id = $1
						AND dt.lease_token = $2
						AND dt.lease_until > clock_timestamp()
						AND clock_timestamp() < c.started_at + INTERVAL '12 hours'
						AND dt.status = 'Processing'
						RETURNING attempt_count, attempt_in_progress;`

	var (
		attemptCount      int
		attemptInProgress bool
	)
	err = tx.QueryRow(ctx, sqlIncrease, task.id, task.LeaseToken).Scan(&attemptCount, &attemptInProgress)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrAttemptNotAllowed
		}
		return nil, fmt.Errorf("increase attempt count and set in_progress task %d: %w", task.id, err)
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit tx start attempt for task %d: %w", task.id, err)
	}

	task.attemptCount = attemptCount
	task.attemptInProgress = attemptInProgress

	return task, nil
}

func (r *Repository) MarkSent(ctx context.Context, task *ClaimedTask) error {
	sql := `UPDATE delivery_tasks
			SET finished_at = clock_timestamp(),
				status = 'Sent',
				lease_token = NULL,
				lease_until = NULL,
				attempt_in_progress = FALSE
			WHERE
				id = $1
				AND status = 'Processing'
				AND lease_token = $2
				AND attempt_in_progress = TRUE;`

	tag, err := r.pool.Exec(ctx, sql, task.id, task.LeaseToken)
	if err != nil {
		return fmt.Errorf("query mark sent task %d: %w", task.id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrLeaseLost
	}

	return nil
}
