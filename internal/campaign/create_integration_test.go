package campaign

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"notifyhub/internal/postgres"
)

// TEST_DATABASE_URL должна указывать на тестовую PostgreSQL с миграцией 008.
func TestConcurrentCreateCampaign(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run the PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool, err := postgres.ConnectDB(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	token := rand.Text()
	email := token + "@example.test"
	var creatorID, audienceID int64
	err = pool.QueryRow(ctx, `INSERT INTO users (name, email, password_hash)
		VALUES ('campaign test', $1, 'unused') RETURNING id`, email).Scan(&creatorID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// Удаление тестового владельца каскадно удаляет его аудиторию и рассылки.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := pool.Exec(ctx, "DELETE FROM users WHERE id = $1 AND email = $2", creatorID, email); err != nil {
			t.Errorf("clean up test user: %v", err)
		}
	})
	err = pool.QueryRow(ctx, `INSERT INTO audiences (creator_id, name, invite_token)
		VALUES ($1, 'campaign test', $2) RETURNING id`, creatorID, token).Scan(&audienceID)
	if err != nil {
		t.Fatal(err)
	}

	service := NewService(NewRepository(pool))
	const requests = 8
	const text = "Тестовая рассылка"
	msg, err := NewMessage(TextType, text, "", "")
	if err != nil {
		t.Fatal(err)
	}
	key := rand.Text()
	type result struct {
		campaign *Campaign
		isNew    bool
		err      error
	}
	results := make(chan result, requests)
	start := make(chan struct{})
	var ready sync.WaitGroup
	ready.Add(requests)
	for range requests {
		go func() {
			ready.Done()
			<-start
			c, isNew, err := service.Create(ctx, creatorID, audienceID, msg, key)
			results <- result{c, isNew, err}
		}()
	}
	ready.Wait()
	close(start)

	created := 0
	var id int64
	for range requests {
		r := <-results
		if r.err != nil || r.campaign == nil {
			t.Errorf("Create() campaign = %v, error = %v", r.campaign, r.err)
			continue
		}
		if r.isNew {
			created++
		}
		c := r.campaign
		if id == 0 {
			id = c.id
		}
		if c.id <= 0 || c.id != id || c.creatorID != creatorID || c.audienceID != audienceID ||
			c.status != Draft || c.message.text != text || c.createdAt.IsZero() {
			t.Errorf("expected draft %d for creator %d and audience %d, got %+v", id, creatorID, audienceID, c)
		}
	}
	if created != 1 {
		t.Errorf("isNew=true returned %d times, want 1", created)
	}

	var count, savedID int64
	err = pool.QueryRow(ctx, `SELECT count(*), COALESCE(min(id), 0) FROM campaigns
		WHERE creator_id = $1 AND idempotency_key = $2`, creatorID, key).Scan(&count, &savedID)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 || savedID != id {
		t.Errorf("found %d rows with minimum ID %d, want one row with ID %d", count, savedID, id)
	}

	t.Run("telegram photo replay", func(t *testing.T) {
		key := "tg:" + rand.Text()
		photo := func(fileID, caption string) Message {
			t.Helper()
			m, err := NewMessage(PhotoType, "", fileID, caption)
			if err != nil {
				t.Fatal(err)
			}
			return m
		}
		m := photo("file", "caption")
		first, created, err := service.Create(ctx, creatorID, audienceID, m, key)
		if err != nil || !created {
			t.Fatalf("first create: created=%t err=%v", created, err)
		}
		replay, created, err := service.Create(ctx, creatorID, audienceID, m, key)
		if err != nil || created || replay.id != first.id || replay.message != m {
			t.Fatalf("replay: campaign=%+v created=%t err=%v", replay, created, err)
		}
		for _, changed := range []Message{photo("other", "caption"), photo("file", "other")} {
			if _, _, err := service.Create(ctx, creatorID, audienceID, changed, key); !errors.Is(err, ErrIdempotencyConflict) {
				t.Fatalf("changed media: %v", err)
			}
		}
		if err := service.UpdateCampaign(ctx, creatorID, first.id, "text"); !errors.Is(err, ErrTextForbidden) {
			t.Fatalf("text update on photo: %v", err)
		}
	})
}
