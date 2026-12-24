package campaign

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, campaign *Campaign, hash [32]byte, idempKey string) (*Campaign, bool, error) {
	sql := `INSERT INTO campaigns(creator_id, audience_id, idempotency_key, request_hash, status, message_type, message_text)
	VALUES ($1,$2,$3,$4,$5,$6,$7)
	ON CONFLICT (creator_id, idempotency_key) DO NOTHING
	RETURNING id, created_at;`

	createdCamp := *campaign

	err := r.pool.QueryRow(
		ctx,
		sql,
		campaign.creatorID,
		campaign.audienceID,
		idempKey,
		hash[:],
		campaign.status,
		campaign.message.messageType,
		campaign.message.text,
	).Scan(&createdCamp.id, &createdCamp.createdAt)

	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) &&
			pgErr.ConstraintName == "campaigns_creator_id_audience_id_fkey" &&
			pgErr.Code == "23503" {
			return nil, false, ErrAudienceNotFound
		}

		return nil, false, fmt.Errorf("create new campaign: %w", err)
	}

	if errors.Is(err, pgx.ErrNoRows) {
		existingCamp := *campaign
		var existingHash []byte
		// SELECT уже существующей рассылки
		sql := `SELECT id, created_at, COALESCE(message_text, ''), status,
       			scheduled_at, started_at, closed_at,
        		message_type, COALESCE(message_file_id, ''), COALESCE(message_caption, ''), request_hash FROM campaigns
			WHERE creator_id = $1
				AND idempotency_key = $2;`

		err := r.pool.QueryRow(ctx, sql, campaign.creatorID, idempKey).Scan(
			&existingCamp.id,
			&existingCamp.createdAt,
			&existingCamp.message.text,
			&existingCamp.status,
			&existingCamp.scheduledAt,
			&existingCamp.startedAt,
			&existingCamp.closedAt,
			&existingCamp.message.messageType,
			&existingCamp.message.fileID,
			&existingCamp.message.caption,
			&existingHash,
		)

		if err != nil {
			return nil, false, fmt.Errorf("select existing campaign: %w", err)
		}

		if !bytes.Equal(hash[:], existingHash) {
			return nil, false, ErrIdempotencyConflict
		}

		return &existingCamp, false, nil
	}

	return &createdCamp, true, nil
}
