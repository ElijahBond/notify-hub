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

func (r *Repository) UpdateCampaign(ctx context.Context, newCampaign Campaign) error {
	sql := `UPDATE campaigns
			SET message_text = $1
			WHERE creator_id = $2 
				AND id = $3 
				AND status IN ('Draft','Scheduled');`

	tag, err := r.pool.Exec(ctx, sql, newCampaign.message.text, newCampaign.creatorID, newCampaign.id)
	if err != nil {
		return fmt.Errorf("update campaign message: %w", err)
	}

	if tag.RowsAffected() == 0 {
		_, err := r.GetCampaign(ctx, newCampaign.creatorID, newCampaign.id)
		if err != nil {
			return err
		}
		return ErrInvalidCampaignStatus
	}

	return nil
}

func (r *Repository) GetCampaign(ctx context.Context, userID, campID int64) (Campaign, error) {
	sql := `SELECT audience_id, status, message_type, COALESCE(message_text, ''),
       			COALESCE(message_file_id, ''), COALESCE(message_caption, ''),
				created_at ,scheduled_at, started_at, closed_at 
			FROM campaigns
			WHERE creator_id = $1 AND id = $2;`

	var camp Campaign
	camp.id = campID
	camp.creatorID = userID
	err := r.pool.QueryRow(ctx, sql, userID, campID).Scan(
		&camp.audienceID,
		&camp.status,
		&camp.message.messageType,
		&camp.message.text,
		&camp.message.fileID,
		&camp.message.caption,
		&camp.createdAt,
		&camp.scheduledAt,
		&camp.startedAt,
		&camp.closedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Campaign{}, ErrCampaignNotFound
		}
		return Campaign{}, fmt.Errorf("get campaign query: %w", err)
	}

	return camp, nil
}

func (r *Repository) GetCampaigns(ctx context.Context, userID int64) ([]Campaign, error) {
	sql := `SELECT id, audience_id, status, message_type, COALESCE(message_text, ''),
       			COALESCE(message_file_id, ''), COALESCE(message_caption, ''),
				created_at ,scheduled_at, started_at, closed_at 
			FROM campaigns
			WHERE creator_id = $1
			ORDER BY created_at DESC, id DESC;`

	rows, err := r.pool.Query(ctx, sql, userID)
	if err != nil {
		return nil, fmt.Errorf("get campaign query: %w", err)
	}
	defer rows.Close()

	camps := []Campaign{}

	for rows.Next() {
		var camp Campaign
		camp.creatorID = userID
		err = rows.Scan(
			&camp.id,
			&camp.audienceID,
			&camp.status,
			&camp.message.messageType,
			&camp.message.text,
			&camp.message.fileID,
			&camp.message.caption,
			&camp.createdAt,
			&camp.scheduledAt,
			&camp.startedAt,
			&camp.closedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("get campaigns scan: %w", err)
		}

		camps = append(camps, camp)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("get campaigns error: %w", err)
	}

	return camps, nil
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
        		message_type, COALESCE(message_file_id, ''), COALESCE(message_caption, ''), request_hash 
			FROM campaigns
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
