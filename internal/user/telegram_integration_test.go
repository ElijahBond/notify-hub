package user

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestGetUserIDByTelegramID(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run the PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	// Временная таблица видна только в создавшем её соединении.
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, `CREATE TEMP TABLE users (LIKE public.users INCLUDING DEFAULTS);
		INSERT INTO pg_temp.users (id, name, email, password_hash, telegram_user_id)
		VALUES (10, 'owner', 'owner@example.test', 'unused', 20),
		       (20, 'other', 'other@example.test', 'unused', NULL)`)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewRepository(pool)
	id, err := repo.GetUserIDByTelegramID(ctx, 20)
	if err != nil || id != 10 {
		t.Fatalf("Telegram ID 20: got user %d, error %v, want user 10", id, err)
	}
	id, err = repo.GetUserIDByTelegramID(ctx, 10)
	if !errors.Is(err, ErrUserNotFound) || id != 0 {
		t.Fatalf("Telegram ID 10: got user %d, error %v, want 0 and ErrUserNotFound", id, err)
	}
}
