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

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) SaveRefreshToken(ctx context.Context, tokenHash [32]byte, userID int64, expiresAt time.Time) error {
	sql := `INSERT INTO refresh_tokens (user_id, hash_token, expires_at)
	VALUES ($1,$2,$3);`

	_, err := r.pool.Exec(ctx, sql, userID, tokenHash[:], expiresAt)
	if err != nil {
		return fmt.Errorf("save refresh token: %w", err)
	}

	return nil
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
