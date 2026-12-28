package tgbot

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"
	"sync/atomic"
	"testing"

	"notifyhub/internal/app"
	"notifyhub/internal/campaign"
	"notifyhub/internal/configs"
	"notifyhub/internal/postgres"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

func TestParseCampaignMessage(t *testing.T) {
	for _, tc := range []struct {
		kind  campaign.MessageType
		input models.Message
	}{
		{campaign.TextType, models.Message{Text: "текст"}},
		{campaign.PhotoType, models.Message{Photo: []models.PhotoSize{{FileID: "small"}, {FileID: "file"}}, Caption: "подпись"}},
		{campaign.VideoType, models.Message{Video: &models.Video{FileID: "file"}}},
		{campaign.VideoNoteType, models.Message{VideoNote: &models.VideoNote{FileID: "file"}}},
		{campaign.VoiceType, models.Message{Voice: &models.Voice{FileID: "file"}}},
		{campaign.AudioType, models.Message{Audio: &models.Audio{FileID: "file"}}},
		{campaign.DocumentType, models.Message{Document: &models.Document{FileID: "file"}}},
		{campaign.AnimationType, models.Message{Animation: &models.Animation{FileID: "file"}, Document: &models.Document{FileID: "fallback"}}},
	} {
		t.Run(string(tc.kind), func(t *testing.T) {
			fileID := "file"
			if tc.kind == campaign.TextType {
				fileID = ""
			}
			want, err := campaign.NewMessage(tc.kind, tc.input.Text, fileID, tc.input.Caption)
			if err != nil {
				t.Fatal(err)
			}
			got, err := parseCampaignMessage(&tc.input)
			if err != nil || got != want {
				t.Fatalf("got %+v, %v, want %+v", got, err, want)
			}
		})
	}
	if _, err := parseCampaignMessage(&models.Message{Sticker: &models.Sticker{}}); !errors.Is(err, campaign.ErrUnknownType) {
		t.Fatalf("sticker: %v", err)
	}
}

// Подменяем только Telegram. Обработчик, сервисы и PostgreSQL работают вместе.
func TestCampaignDialog(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run the PostgreSQL integration test")
	}
	ctx := t.Context()
	pool, err := postgres.ConnectDB(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	n, err := rand.Int(rand.Reader, big.NewInt(1<<50))
	if err != nil {
		t.Fatal(err)
	}
	owner := n.Int64() + 1
	other := owner + 1
	token := rand.Text()
	var creator, audience int64
	err = pool.QueryRow(ctx, `INSERT INTO users (name,email,password_hash,telegram_user_id)
		VALUES ('owner',$1,'unused',$2) RETURNING id`, token+"@example.test", owner).Scan(&creator)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	defer exec("DELETE FROM users WHERE id=$1", creator)
	exec("INSERT INTO users(name,email,password_hash,telegram_user_id) VALUES('other',$1,'unused',$2)", token+"2@example.test", other)
	defer exec("DELETE FROM users WHERE telegram_user_id=$1", other)
	err = pool.QueryRow(ctx, "INSERT INTO audiences(creator_id,name,invite_token) VALUES($1,'test',$2) RETURNING id", creator, token).Scan(&audience)
	if err != nil {
		t.Fatal(err)
	}
	defer exec("DELETE FROM campaigns WHERE creator_id=$1", creator)

	type call struct{ method, text, keyboard string }
	calls := make(chan call, 32)
	var losePreviewResponse atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := path.Base(r.URL.Path)
		calls <- call{method, r.FormValue("text"), r.FormValue("reply_markup")}
		if method == "copyMessage" && losePreviewResponse.Swap(false) {
			return // Telegram получил запрос, но ответ потерян.
		}
		result := `{"message_id":50}`
		if method == "answerCallbackQuery" {
			result = "true"
		}
		fmt.Fprintf(w, `{"ok":true,"result":%s}`, result)
	}))
	defer server.Close()
	b, err := bot.New("test", bot.WithServerURL(server.URL), bot.WithSkipGetMe())
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(app.NewServices(pool, configs.Config{}))
	next := func(method string) call {
		t.Helper()
		select {
		case c := <-calls:
			if c.method != method {
				t.Fatalf("got %+v, want %s", c, method)
			}
			return c
		default:
			t.Fatalf("missing %s", method)
			return call{}
		}
	}
	button := func(c call, row int) string {
		t.Helper()
		var k models.InlineKeyboardMarkup
		if err := json.Unmarshal([]byte(c.keyboard), &k); err != nil {
			t.Fatal(err)
		}
		return k.InlineKeyboard[row][0].CallbackData
	}
	click := func(id int64, data string) {
		t.Helper()
		h.Handle(ctx, b, &models.Update{CallbackQuery: &models.CallbackQuery{ID: rand.Text(), From: models.User{ID: id}, Data: data,
			Message: models.MaybeInaccessibleMessage{Message: &models.Message{ID: 50, Chat: models.Chat{ID: id, Type: models.ChatTypePrivate}}}}})
	}
	answer := func(part string) {
		t.Helper()
		if got := next("answerCallbackQuery").text; !strings.Contains(got, part) {
			t.Fatalf("answer %q, want %q", got, part)
		}
	}
	click(owner, "create_campaign")
	choose := button(next("sendMessage"), 0)
	answer("")
	click(other, choose)
	answer("не найдена")
	create := func(retry bool) call {
		t.Helper()
		click(owner, choose)
		next("sendMessage")
		answer("")
		var stale string
		if retry {
			losePreviewResponse.Store(true)
			h.Handle(ctx, b, &models.Update{Message: &models.Message{
				ID: 11, Chat: models.Chat{ID: owner, Type: models.ChatTypePrivate},
				From: &models.User{ID: owner}, Text: "Старый текст",
			}})
			stale = button(next("copyMessage"), 0)
			next("sendMessage")
		}
		h.Handle(ctx, b, &models.Update{Message: &models.Message{ID: 12, Chat: models.Chat{ID: owner, Type: models.ChatTypePrivate}, From: &models.User{ID: owner}, Photo: []models.PhotoSize{{FileID: "photo-id"}}, Caption: "caption"}})
		confirm := button(next("copyMessage"), 0)
		if retry {
			click(owner, stale)
			answer("устарело")
		}
		click(owner, confirm)
		choice := next("sendMessage")
		answer("")
		click(owner, confirm)
		answer("устарело")
		return choice
	}
	first := create(true)
	click(owner, button(first, 1))
	next("editMessageText")
	answer("сохранён")
	second := create(false)
	start := button(second, 0)
	if start == button(first, 0) {
		t.Fatal("independent drafts have the same ID")
	}
	click(other, start)
	next("editMessageText")
	answer("не найдена")
	click(owner, start)
	answer("нет активных")
	exec("INSERT INTO subscribers(telegram_user_id) VALUES($1)", owner)
	defer exec("DELETE FROM subscribers WHERE telegram_user_id=$1", owner)
	defer exec("DELETE FROM delivery_tasks WHERE campaign_id IN (SELECT id FROM campaigns WHERE creator_id=$1)", creator)
	exec("INSERT INTO subscriptions(audience_id,subscriber_id) SELECT $1,id FROM subscribers WHERE telegram_user_id=$2", audience, owner)
	click(owner, start)
	next("editMessageText")
	answer("запущена")
	click(owner, start)
	next("editMessageText")
	answer("не в черновиках")
	var tasks int
	err = pool.QueryRow(ctx, `SELECT count(*) FROM delivery_tasks d
        JOIN campaigns c ON c.id=d.campaign_id JOIN subscribers s ON s.id=d.subscriber_id
        WHERE c.creator_id=$1 AND c.status='Active' AND s.telegram_user_id=$2 AND d.status='Pending'`, creator, owner).Scan(&tasks)
	if err != nil || tasks != 1 {
		t.Fatalf("pending tasks=%d err=%v", tasks, err)
	}
	var total, drafts, active int
	err = pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE status='Draft'),
		count(*) FILTER(WHERE status='Active' AND message_type='photo' AND message_text IS NULL AND message_file_id='photo-id' AND message_caption='caption')
		FROM campaigns WHERE creator_id=$1`, creator).Scan(&total, &drafts, &active)
	if err != nil || total != 2 || drafts != 1 || active != 1 {
		t.Fatalf("total=%d drafts=%d active=%d err=%v", total, drafts, active, err)
	}
}
