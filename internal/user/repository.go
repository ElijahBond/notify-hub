package user

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

type executor interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) GetUserIDByTelegramID(ctx context.Context, telegramUserID int64) (int64, error) {
	sql := `SELECT id FROM users WHERE telegram_user_id=$1;`

	var userID int64
	if err := r.pool.QueryRow(ctx, sql, telegramUserID).Scan(&userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrUserNotFound
		}

		return 0, fmt.Errorf("getUserIDByTelegramID/ query user: %w", err)
	}

	return userID, nil
}

func (r *Repository) BindTelegram(ctx context.Context, tokenHash [32]byte, telegramUserID int64) error {
	sql := `SELECT creator_id FROM tg_token
	WHERE token_hash = $1 AND expires_at > clock_timestamp()
	FOR UPDATE;`

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("BindTelegram tx begin: %w", err)
	}
	defer tx.Rollback(ctx)

	var creatorID int64
	err = tx.QueryRow(ctx, sql, tokenHash[:]).Scan(&creatorID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidToken
		}
		return fmt.Errorf("bind telegram: %w", err)
	}

	sqlUpd := `UPDATE users
	SET telegram_user_id = $1
	WHERE id = $2 AND telegram_user_id IS NULL;`

	var pgErr *pgconn.PgError
	tag, err := tx.Exec(ctx, sqlUpd, telegramUserID, creatorID)
	if err != nil {
		if errors.As(err, &pgErr) &&
			pgErr.ConstraintName == "users_telegram_user_id_unique" {
			return ErrTelegramAlreadyLinked
		}
		return fmt.Errorf("update telegram userID error: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrUserAlreadyLinked
	}

	sqlDeleteToken := `DELETE FROM tg_token WHERE creator_id = $1;`
	_, err = tx.Exec(ctx, sqlDeleteToken, creatorID)
	if err != nil {
		return fmt.Errorf("delete token error: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("BindTelegram commit error: %w", err)
	}

	return nil
}

func (r *Repository) CreateLink(ctx context.Context, userID int64, tokenHash [32]byte) (time.Time, error) {
	sql := `INSERT INTO tg_token (creator_id, token_hash)
	VALUES ($1, $2)
	ON CONFLICT (creator_id) DO UPDATE
	SET
		expires_at = EXCLUDED.expires_at,
		token_hash = EXCLUDED.token_hash
		RETURNING expires_at;`

	var expiresAt time.Time
	if err := r.pool.QueryRow(ctx, sql, userID, tokenHash[:]).Scan(&expiresAt); err != nil {
		return time.Time{}, fmt.Errorf("insert link error: %w", err)
	}

	return expiresAt, nil
}

func (r *Repository) DeleteRefreshToken(ctx context.Context, hash [32]byte) error {
	sql := `DELETE FROM refresh_tokens WHERE hash_token = $1;`

	_, err := r.pool.Exec(ctx, sql, hash[:])
	if err != nil {
		return fmt.Errorf("delete refresh token: %w", err)
	}
	return nil
}

func (r *Repository) GetUserByID(ctx context.Context, userID int64) (*CurrentUser, error) {
	sql := `SELECT id,name,email,role, 
		telegram_user_id IS NOT NULL AS telegram_linked
		FROM users WHERE id = $1;`

	var u CurrentUser
	if err := r.pool.QueryRow(ctx, sql, userID).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.TGLinked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}

		return nil, fmt.Errorf("get user by id: %w", err)
	}

	return &u, nil
}

func (r *Repository) RotateRefreshToken(ctx context.Context, oldHash, newHash [32]byte, expiresAt time.Time) (int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("rotate refresh token: %w", err)
	}
	defer tx.Rollback(ctx)

	sql := `DELETE FROM refresh_tokens WHERE hash_token = $1 AND expires_at > NOW() RETURNING user_id;`
	var userID int64
	err = tx.QueryRow(ctx, sql, oldHash[:]).Scan(&userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrInvalidToken
		}

		return 0, fmt.Errorf("delete token error: %w", err)
	}

	err = insertRefreshToken(ctx, tx, newHash, userID, expiresAt)
	if err != nil {
		return 0, err
	}

	err = tx.Commit(ctx)
	if err != nil {
		return 0, fmt.Errorf("commit error: %w", err)
	}

	return userID, nil
}

func (r *Repository) SaveRefreshToken(ctx context.Context, tokenHash [32]byte, userID int64, expiresAt time.Time) error {
	return insertRefreshToken(ctx, r.pool, tokenHash, userID, expiresAt)
}

func (r *Repository) SearchUserByEmail(ctx context.Context, email string) (*User, error) {
	sql := `SELECT id,name,email,password_hash, registered_at, role, telegram_user_id 
	FROM users WHERE email = $1;`

	var u User
	err := r.pool.QueryRow(ctx, sql, email).Scan(&u.id, &u.name, &u.email, &u.passwordHash, &u.registeredAt, &u.role, &u.telegramUserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}

		return nil, fmt.Errorf("search user by email: %w", err)
	}

	return &u, nil
}

func (r *Repository) CreateUser(ctx context.Context, u *User) error {
	sql := `INSERT INTO users (name, email, password_hash, role)
	VALUES ($1, $2, $3, $4)
	RETURNING id, registered_at;`

	var pgErr *pgconn.PgError
	err := r.pool.QueryRow(ctx, sql, u.name, u.email, u.passwordHash, u.role).Scan(&u.id, &u.registeredAt)
	if err != nil {
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
			return ErrEmailAlreadyExists
		}

		return fmt.Errorf("create user: %w", err)
	}

	return nil
}

func insertRefreshToken(ctx context.Context, db executor, tokenHash [32]byte, userID int64, expiresAt time.Time) error {
	sql := `INSERT INTO refresh_tokens (user_id, hash_token, expires_at)
	VALUES ($1,$2,$3);`

	_, err := db.Exec(ctx, sql, userID, tokenHash[:], expiresAt)
	if err != nil {
		return fmt.Errorf("save refresh token: %w", err)
	}

	return nil
}
