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

func (r *Repository) Unsubscribe(ctx context.Context, subscriptionID, telegramUserID int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("unsubscribe/begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	sql := `SELECT 1
			FROM audiences a
			JOIN subscriptions sbns ON sbns.audience_id = a.id
			JOIN subscribers sub ON sub.id = sbns.subscriber_id
			WHERE sub.telegram_user_id=$1  AND sbns.id = $2
			FOR UPDATE OF a;`
	err = tx.QueryRow(ctx, sql, telegramUserID, subscriptionID).Scan(nil)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("lock err: %w", err)
	}

	sql = `UPDATE subscriptions sbns
	SET is_active = FALSE,
		unsubscribed_at = statement_timestamp()
	FROM subscribers sub
	WHERE sub.id = sbns.subscriber_id 
		AND sub.telegram_user_id=$1 
		AND sbns.id = $2 
		AND sbns.is_active = TRUE;`

	_, err = tx.Exec(ctx, sql, telegramUserID, subscriptionID)
	if err != nil {
		return fmt.Errorf("unsubscribe error: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("unsubscribe/commit unsubscribe: %w", err)
	}

	return nil
}

func (r *Repository) GetAll(ctx context.Context, telegramUserID int64) ([]SubscriptionInfo, error) {
	sql := `SELECT subns.id, a.name 
	FROM audiences a
	JOIN subscriptions subns ON subns.audience_id = a.id AND subns.is_active = TRUE
	JOIN subscribers subs ON subs.id = subns.subscriber_id
	WHERE subs.telegram_user_id = $1;`

	rows, err := r.pool.Query(ctx, sql, telegramUserID)
	if err != nil {
		return []SubscriptionInfo{}, fmt.Errorf("get all subscriptions: %w", err)
	}
	defer rows.Close()

	var subs []SubscriptionInfo
	for rows.Next() {
		var s SubscriptionInfo
		if err = rows.Scan(&s.ID, &s.AudienceName); err != nil {
			return []SubscriptionInfo{}, fmt.Errorf("scan all subscriptions: %w", err)
		}

		subs = append(subs, s)
	}

	if err = rows.Err(); err != nil {
		return []SubscriptionInfo{}, fmt.Errorf("get all subscriptions: %w", err)
	}

	return subs, nil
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
