package campaign

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestReadyCampaignsPagination(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run the PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	// Все запросы должны видеть одну и ту же временную таблицу.
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, `CREATE TEMP TABLE campaigns
		(LIKE public.campaigns INCLUDING DEFAULTS INCLUDING CONSTRAINTS)`)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool)
	cutoff := time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC)
	if got, err := repo.ReadyCampaigns(ctx, nil, cutoff); err != nil || len(got) != 0 {
		t.Fatalf("empty table: got %v, error %v", got, err)
	}

	// 21 рассылка с одной датой пересекает границу порций.
	// У более поздней рассылки ID меньше, чем у всех предыдущих.
	due := cutoff.Add(-time.Hour)
	_, err = pool.Exec(ctx, `INSERT INTO pg_temp.campaigns
		(id, creator_id, audience_id, idempotency_key, request_hash, message_type,
		 created_at, status, scheduled_at, closed_at)
		SELECT n, 10, 11, n::text, 'test', 'text', $1::timestamptz - interval '1 day',
			CASE WHEN n = 23 THEN 'Cancelled' ELSE 'Scheduled' END,
			CASE WHEN n = 1 THEN $2::timestamptz
			     WHEN n = 24 THEN $2 + interval '1 microsecond' ELSE $1 END,
			CASE WHEN n = 23 THEN $1 END
		FROM generate_series(1, 24) AS n`, due, cutoff)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := repo.ReadyCampaigns(ctx, nil, due.Add(-time.Microsecond)); err != nil || len(got) != 0 {
		t.Fatalf("before first scheduled time: got %v, error %v", got, err)
	}
	first, err := repo.ReadyCampaigns(ctx, nil, cutoff)
	if err != nil || len(first) != 20 {
		t.Fatalf("first page: got %d rows, error %v", len(first), err)
	}
	for i, c := range first {
		if c.CampaignID != int64(i+2) || c.CreatorID != 10 || !c.ScheduledAt.Equal(due) {
			t.Fatalf("first page row %d: %+v", i, c)
		}
	}
	last := first[len(first)-1]
	cursor := &CampaignCursor{CampaignID: last.CampaignID, ScheduledAt: last.ScheduledAt}
	second, err := repo.ReadyCampaigns(ctx, cursor, cutoff)
	if err != nil || len(second) != 2 || second[0].CampaignID != 22 || second[1].CampaignID != 1 {
		t.Fatalf("second page: want IDs [22 1], got %v, error %v", second, err)
	}
	cursor = &CampaignCursor{CampaignID: 1, ScheduledAt: cutoff}
	end, err := repo.ReadyCampaigns(ctx, cursor, cutoff)
	if err != nil || len(end) != 0 {
		t.Fatalf("after last row: got %v, error %v", end, err)
	}
	next, err := repo.ReadyCampaigns(ctx, cursor, cutoff.Add(time.Microsecond))
	if err != nil || len(next) != 1 || next[0].CampaignID != 24 {
		t.Fatalf("one microsecond later: want ID 24, got %v, error %v", next, err)
	}
}
