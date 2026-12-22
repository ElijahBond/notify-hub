package subscriber

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) UpdateBlockStatus(
	ctx context.Context,
	telegramUserID int64,
	isBlocked bool,
	eventTime time.Time,
	eventID int64,
) error {
	sql := `UPDATE subscribers
		SET is_blocked = $1,
			block_status_update_id = $2,
			block_status_updated_at = $3
		WHERE 
			telegram_user_id = $4
			AND (
				block_status_updated_at IS NULL
				OR 
				block_status_updated_at < $3
				OR (
				block_status_updated_at = $3 AND block_status_update_id < $2
				));`

	_, err := r.pool.Exec(ctx, sql, isBlocked, eventID, eventTime, telegramUserID)
	if err != nil {
		return fmt.Errorf("block status update error: %w", err)
	}

	return nil
}
