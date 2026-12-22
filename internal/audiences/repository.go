package audiences

import (
	"context"
	"errors"
	"fmt"
	"notifyhub/internal/user"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) GetSubscribers(ctx context.Context, creatorID, audienceID int64) ([]SubscriberInfo, error) {
	slq := `SELECT s.subscriber_id, s.subscribed_at
	FROM subscriptions s
	RIGHT JOIN audiences a ON a.id = s.audience_id AND s.is_active = TRUE
	WHERE a.id = $1 
	AND a.creator_id = $2;`

	rows, err := r.pool.Query(ctx, slq, audienceID, creatorID)
	if err != nil {
		return nil, fmt.Errorf("get subscribers query error: %w", err)
	}
	defer rows.Close()

	var subsInfo []SubscriberInfo
	found := false
	for rows.Next() {
		found = true
		var id *int64
		var subAt *time.Time
		if err := rows.Scan(&id, &subAt); err != nil {
			return nil, fmt.Errorf("get subscribers scan error: %w", err)
		}

		if id == nil {
			return []SubscriberInfo{}, nil
		}

		si := SubscriberInfo{
			ID:           *id,
			SubscribedAt: *subAt,
		}
		subsInfo = append(subsInfo, si)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("get subscribers rows.Err error: %w", err)
	}

	if !found {
		return nil, ErrAudienceNotFound
	}

	return subsInfo, nil
}

func (r *Repository) RenameAudience(ctx context.Context, userID, audienceID int64, newName string) (Audience, error) {
	sql := `UPDATE audiences SET name = $1
	WHERE creator_id = $2 AND id = $3
	RETURNING id, creator_id, name, invite_token, created_at;`

	var audience Audience
	err := r.pool.QueryRow(ctx, sql, newName, userID, audienceID).Scan(
		&audience.id,
		&audience.creatorID,
		&audience.name,
		&audience.inviteToken,
		&audience.createdAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Audience{}, ErrAudienceNotFound
		}
		return Audience{}, fmt.Errorf("query rename audience: %w", err)
	}

	return audience, nil
}

func (r *Repository) GetAudience(ctx context.Context, userID, audienceID int64) (Audience, error) {
	sql := `SELECT id, creator_id, name, invite_token, created_at
	FROM audiences
	WHERE creator_id = $1 AND id = $2;`

	var audience Audience
	err := r.pool.QueryRow(ctx, sql, userID, audienceID).Scan(
		&audience.id,
		&audience.creatorID,
		&audience.name,
		&audience.inviteToken,
		&audience.createdAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Audience{}, ErrAudienceNotFound
		}
		return Audience{}, fmt.Errorf("get audience: %w", err)
	}

	return audience, nil
}

func (r *Repository) GetAudiences(ctx context.Context, userID int64) ([]Audience, error) {
	sql := `SELECT id, creator_id, name, invite_token, created_at FROM audiences WHERE creator_id = $1`

	rows, err := r.pool.Query(ctx, sql, userID)
	if err != nil {
		return nil, fmt.Errorf("get audiences error: %w", err)
	}
	defer rows.Close()

	audiences := []Audience{}
	for rows.Next() {
		var audience Audience
		if err := rows.Scan(&audience.id, &audience.creatorID, &audience.name, &audience.inviteToken, &audience.createdAt); err != nil {
			return nil, fmt.Errorf("scan error: %w", err)
		}

		audiences = append(audiences, audience)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("rows error: %w", err)
	}

	return audiences, nil
}

func (r *Repository) Create(ctx context.Context, audience *Audience) (*Audience, error) {
	sqlLock := `SELECT role FROM users WHERE id = $1 FOR UPDATE;`
	sql := `SELECT COUNT(*) FROM audiences WHERE creator_id = $1;`

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("tx begin: %w", err)
	}
	defer tx.Rollback(ctx)

	var role user.Role
	if err = tx.QueryRow(ctx, sqlLock, audience.creatorID).Scan(&role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, user.ErrUserNotFound
		}
		return nil, fmt.Errorf("select user for update: %w", err)
	}

	if role == user.Demo {
		var count int
		if err := tx.QueryRow(ctx, sql, audience.creatorID).Scan(&count); err != nil {
			return nil, fmt.Errorf("count number of audiences: %w", err)
		}

		if count >= maxAudience {
			return nil, ErrExceededAudienceAmount
		}
	}

	sqlInsert := `INSERT INTO audiences (creator_id, name, invite_token) 
	VALUES ($1,$2,$3) RETURNING id, created_at;`

	err = tx.QueryRow(ctx, sqlInsert, audience.creatorID, audience.name, audience.inviteToken).Scan(&audience.id, &audience.createdAt)
	if err != nil {
		return nil, fmt.Errorf("insert audience: %w", err)
	}
	err = tx.Commit(ctx)
	if err != nil {
		return nil, fmt.Errorf("create audience commit error: %w", err)
	}
	return audience, nil
}
