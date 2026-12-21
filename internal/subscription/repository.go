package subscription

import (
	"context"
	"errors"
	"fmt"
	"notifyhub/internal/user"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Subscribe(ctx context.Context, token string, telegramUserID int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("Subscribe tx begin: %w", err)
	}
	defer tx.Rollback(ctx)

	sql := `SELECT id, creator_id FROM audiences WHERE invite_token = $1;`
	var audienceID, creatorID int64
	if err = tx.QueryRow(ctx, sql, token).Scan(&audienceID, &creatorID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrBrokenLink
		}
		return fmt.Errorf("subscribe select from audiences: %w", err)
	}

	slqLock := `SELECT role FROM users WHERE id = $1 FOR SHARE;`
	var creatorRole string
	if err = tx.QueryRow(ctx, slqLock, creatorID).Scan(&creatorRole); err != nil {
		return fmt.Errorf("subscribe select from users: %w", err)
	}

	slqLockA := `SELECT 1 FROM audiences WHERE id = $1 FOR UPDATE;`
	if err = tx.QueryRow(ctx, slqLockA, audienceID).Scan(nil); err != nil {
		return fmt.Errorf("subscribe lock audiences: %w", err)
	}

	sqlS := `SELECT sub.id, s.is_active 
		FROM  subscribers sub
		LEFT JOIN subscriptions s ON s.subscriber_id = sub.id AND s.audience_id = $2
		WHERE sub.telegram_user_id = $1;`
	var subscriberID int64
	var isActive *bool
	if err = tx.QueryRow(ctx, sqlS, telegramUserID, audienceID).Scan(&subscriberID, &isActive); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("subscribe join error: %w", err)
	}
	if isActive != nil && *isActive {
		return nil
	}

	if creatorRole == string(user.Demo) {
		sqlLimit := `SELECT COUNT(*) FROM subscriptions WHERE audience_id = $1 AND is_active = TRUE;`
		var count int
		if err = tx.QueryRow(ctx, sqlLimit, audienceID).Scan(&count); err != nil {
			return fmt.Errorf("subscribe count limit: %w", err)
		}

		if count >= demoSubscribersLimit {
			return ErrLimitSubsExceed
		}
	}

	if subscriberID == 0 {
		// создать нового
		sql := `INSERT INTO subscribers (telegram_user_id)
			VALUES ($1) ON CONFLICT (telegram_user_id) DO NOTHING
			RETURNING id;`

		if err = tx.QueryRow(ctx, sql, telegramUserID).Scan(&subscriberID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("subscribe insert new subscriber: %w", err)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			slqSelect := `SELECT id FROM subscribers WHERE telegram_user_id = $1;`
			if err = tx.QueryRow(ctx, slqSelect, telegramUserID).Scan(&subscriberID); err != nil {
				return fmt.Errorf("subscribe select id subscriber: %w", err)
			}
		}
	}

	// добавить подписку
	if isActive == nil {
		sqlCreate := `INSERT INTO subscriptions (subscriber_id, audience_id)
		VALUES ($1,$2);`
		_, err = tx.Exec(ctx, sqlCreate, subscriberID, audienceID)
		if err != nil {
			return fmt.Errorf("subscribe add new subscribtion: %w", err)
		}
	} else {
		sqlUpd := `UPDATE subscriptions 
			SET is_active = TRUE, subscribed_at = CURRENT_TIMESTAMP, unsubscribed_at = NULL
			WHERE subscriber_id = $1 AND audience_id = $2;`
		_, err = tx.Exec(ctx, sqlUpd, subscriberID, audienceID)
		if err != nil {
			return fmt.Errorf("subscribe upd subscribtion: %w", err)
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("subscribe commit error: %w", err)
	}

	return nil
}
