package campaign

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"notifyhub/internal/user"
	"time"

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

func (r *Repository) ReadyCampaigns(ctx context.Context, cursor *CampaignCursor, currentTime time.Time) ([]ReadyCampaign, error) {
	sql := `SELECT id, creator_id, scheduled_at
			FROM campaigns
			WHERE status = 'Scheduled' 
				AND (
					$1::timestamptz IS NULL
					OR (scheduled_at > $1)
					OR (scheduled_at = $1 AND id > $2)
				)
				AND scheduled_at <= $4
			ORDER BY scheduled_at ASC, id ASC
			LIMIT $3;`

	args := []any{nil, nil, readyCampaignsBatchSize, currentTime}
	if cursor != nil {
		args = []any{cursor.ScheduledAt, cursor.CampaignID, readyCampaignsBatchSize, currentTime}
	}

	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return []ReadyCampaign{}, fmt.Errorf("ready campaigns/query: %w", err)
	}
	defer rows.Close()

	var res []ReadyCampaign
	for rows.Next() {
		var rc ReadyCampaign
		if err := rows.Scan(&rc.CampaignID, &rc.CreatorID, &rc.ScheduledAt); err != nil {
			return []ReadyCampaign{}, fmt.Errorf("ready campaigns/scan: %w", err)
		}
		res = append(res, rc)
	}

	if err = rows.Err(); err != nil {
		return []ReadyCampaign{}, fmt.Errorf("ready campaigns/rows err: %w", err)
	}

	return res, nil
}

func (r *Repository) StartCampaign(ctx context.Context, newCamp Campaign) (Campaign, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Campaign{}, fmt.Errorf("start campaign/begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	sqlLock := `SELECT role FROM users WHERE id = $1 FOR UPDATE;`
	var userRole user.Role
	if err = tx.QueryRow(ctx, sqlLock, newCamp.creatorID).Scan(&userRole); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Campaign{}, ErrCampaignNotFound
		}
		return Campaign{}, fmt.Errorf("start campaign/lock user: %w", err)
	}
	//
	sqlAudienceLock := `SELECT 1 FROM audiences WHERE id = $1 FOR UPDATE;`
	if err = tx.QueryRow(ctx, sqlAudienceLock, newCamp.audienceID).Scan(nil); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Campaign{}, ErrCampaignNotFound
		}
		return Campaign{}, fmt.Errorf("start campaign/audience lock: %w", err)
	}
	//
	sqlCampaignLock := `SELECT status, scheduled_at FROM campaigns WHERE id = $1 FOR UPDATE;`
	var currentStatus CampaignStatus
	var currentScheduledAt *time.Time
	if err = tx.QueryRow(ctx, sqlCampaignLock, newCamp.id).Scan(&currentStatus, &currentScheduledAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Campaign{}, ErrCampaignNotFound
		}
		return Campaign{}, fmt.Errorf("start campaign/campaign lock: %w", err)
	}

	if newCamp.status != currentStatus {
		return Campaign{}, ErrInvalidCampaignStatus
	}

	newCamp.scheduledAt = currentScheduledAt
	//
	currentTime := time.Now()
	if err = newCamp.Start(currentTime); err != nil {
		return Campaign{}, fmt.Errorf("start campaign/validate transition: %w", err)
	}
	//
	sqlDeliveryTasks := `INSERT INTO delivery_tasks (campaign_id, subscriber_id, status)
	SELECT $1, subscriber_id, 'Pending'
	FROM subscriptions
	WHERE is_active = TRUE AND audience_id = $2;`

	tag, err := tx.Exec(ctx, sqlDeliveryTasks, newCamp.id, newCamp.audienceID)
	if err != nil {
		return Campaign{}, fmt.Errorf("start campaign/insert delivery tasks: %w", err)
	}

	if tag.RowsAffected() == 0 {
		if newCamp.scheduledAt == nil {
			return Campaign{}, ErrAudienceIsEmpty
		}

		if err = newCamp.Complete(time.Now()); err != nil {
			return Campaign{}, fmt.Errorf("start campaign/mark complete campaign: %w", err)
		}
	}

	// проверка квот
	if userRole == user.Demo && newCamp.status == Active {
		sqlCount := `SELECT COUNT(*) FILTER (WHERE status = 'Active'), 
			COUNT(*) FILTER (
				WHERE started_at >= date_trunc('day', $2, 'UTC') 
				AND started_at<date_trunc('day', $2, 'UTC') + INTERVAL '24 hours'
				AND counts_toward_daily_quota = TRUE
				)
		FROM campaigns 
		WHERE creator_id = $1 AND mode = 'real';`

		var activeCount, dailyCount int
		if err = tx.QueryRow(ctx, sqlCount, newCamp.creatorID, currentTime).Scan(&activeCount, &dailyCount); err != nil {
			return Campaign{}, fmt.Errorf("start campaign/count active campaigns: %w", err)
		}

		if activeCount >= DemoActiveQuota {
			return Campaign{}, ErrActiveQuotaExceeded
		}

		if dailyCount >= DemoDailyQuota {
			return Campaign{}, ErrDailyQuotaExceeded
		}
	}

	//
	expectedStatus := Draft
	if newCamp.scheduledAt != nil {
		expectedStatus = Scheduled
	}
	sqlUpd := `UPDATE campaigns
		SET started_at = $1,
		status = $2,
		counts_toward_daily_quota = $3,
		closed_at = $4
		WHERE
			creator_id = $5
			AND status = $6
			AND id = $7
			AND ((status = 'Draft')
				OR
				(status = 'Scheduled' AND scheduled_at <= $1))
		RETURNING audience_id, status, message_type,
				COALESCE(message_text, ''), COALESCE(message_file_id, ''),
				COALESCE(message_caption, ''), created_at, scheduled_at,
				started_at, closed_at;`

	err = tx.QueryRow(
		ctx,
		sqlUpd,
		newCamp.startedAt,
		newCamp.status,
		newCamp.status == Active,
		newCamp.closedAt,
		newCamp.creatorID,
		expectedStatus,
		newCamp.id,
	).Scan(
		&newCamp.audienceID,
		&newCamp.status,
		&newCamp.message.messageType,
		&newCamp.message.text,
		&newCamp.message.fileID,
		&newCamp.message.caption,
		&newCamp.createdAt,
		&newCamp.scheduledAt,
		&newCamp.startedAt,
		&newCamp.closedAt)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			sql := `SELECT EXISTS (
						SELECT 1
						FROM campaigns
						WHERE creator_id = $1 AND id = $2);`

			var isExists bool
			err = tx.QueryRow(ctx, sql, newCamp.creatorID, newCamp.id).Scan(&isExists)
			if err != nil {
				return Campaign{}, err
			}
			if !isExists {
				return Campaign{}, ErrCampaignNotFound
			}

			return Campaign{}, ErrInvalidCampaignStatus
		}

		return Campaign{}, fmt.Errorf("start campaign: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return Campaign{}, fmt.Errorf("start campaign/commit updates: %w", err)
	}
	return newCamp, nil
}

func (r *Repository) CancelCampaign(ctx context.Context, newCamp Campaign) (Campaign, error) {
	sql := `UPDATE campaigns
			SET closed_at = $1, status = 'Cancelled'
			WHERE creator_id = $2
				AND id = $3
				AND status IN ('Draft', 'Scheduled','Active')
				AND (started_at IS NULL OR started_at <= $1)
			RETURNING audience_id, status, message_type,
				COALESCE(message_text, ''), COALESCE(message_file_id, ''),
				COALESCE(message_caption, ''), created_at, scheduled_at,
				started_at, closed_at;`

	var camp Campaign
	camp.id = newCamp.id
	camp.creatorID = newCamp.creatorID
	err := r.pool.QueryRow(ctx, sql, newCamp.closedAt, newCamp.creatorID, newCamp.id).Scan(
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
			_, err := r.GetCampaign(ctx, newCamp.creatorID, newCamp.id)
			if err != nil {
				return Campaign{}, err
			}
			return Campaign{}, ErrInvalidCampaignStatus
		}

		return Campaign{}, fmt.Errorf("save campaign cancelled: %w", err)
	}

	return camp, nil
}

func (r *Repository) UnscheduleCampaign(ctx context.Context, newCamp Campaign) (Campaign, error) {
	return r.saveSchedule(ctx, newCamp, Scheduled)
}

func (r *Repository) RescheduleCampaign(ctx context.Context, newCamp Campaign) (Campaign, error) {
	return r.saveSchedule(ctx, newCamp, Scheduled)
}

func (r *Repository) ScheduleCampaign(ctx context.Context, newCamp Campaign) (Campaign, error) {
	return r.saveSchedule(ctx, newCamp, Draft)
}

func (r *Repository) saveSchedule(ctx context.Context, newCamp Campaign, expectedStatus CampaignStatus) (Campaign, error) {
	sql := `UPDATE campaigns
			SET scheduled_at = $1, status = $5
			WHERE creator_id = $2
				AND id = $3
				AND status = $4
			RETURNING audience_id, status, message_type,
				COALESCE(message_text, ''), COALESCE(message_file_id, ''),
				COALESCE(message_caption, ''), created_at, scheduled_at,
				started_at, closed_at;`

	var camp Campaign
	camp.id = newCamp.id
	camp.creatorID = newCamp.creatorID
	err := r.pool.QueryRow(ctx, sql, newCamp.scheduledAt, newCamp.creatorID, newCamp.id, expectedStatus, newCamp.status).Scan(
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
			_, err := r.GetCampaign(ctx, newCamp.creatorID, newCamp.id)
			if err != nil {
				return Campaign{}, err
			}
			return Campaign{}, ErrInvalidCampaignStatus
		}

		return Campaign{}, fmt.Errorf("save campaign schedule: %w", err)
	}

	return camp, nil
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
	sql := `INSERT INTO campaigns(creator_id, audience_id, idempotency_key,
		request_hash, status, message_type, message_text, message_file_id, message_caption)
	VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''))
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
		campaign.message.fileID,
		campaign.message.caption,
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
