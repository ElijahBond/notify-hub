package tgbot

import (
	"context"
	"errors"
	"log"
	"net"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

func Start(ctx context.Context, botToken string) error {
	backoff := time.Second

	var b *bot.Bot
	var err error
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}

		opts := []bot.Option{
			bot.WithErrorsHandler(errorsHandler),
			bot.WithShutdownGrace(5 * time.Second),
			bot.WithDefaultHandler(handler),
		}

		b, err = bot.New(botToken, opts...)
		if err != nil {
			if errors.Is(err, bot.ErrorBadRequest) ||
				errors.Is(err, bot.ErrorUnauthorized) ||
				errors.Is(err, bot.ErrorForbidden) ||
				errors.Is(err, bot.ErrorNotFound) {
				return errors.New("telegram bot initialization failed")
			}

			var delay time.Duration
			var e *bot.TooManyRequestsError
			if errors.As(err, &e) && e.RetryAfter > 0 {
				delay = time.Duration(e.RetryAfter) * time.Second
			} else {
				delay = backoff
				backoff = min(backoff*2, 30*time.Second)
			}

			select {
			case <-ctx.Done():
				return nil
			case <-time.After(delay):
				continue

			}
		}
		break
	}

	log.Println("tg bot starting")
	b.Start(ctx)
	log.Println("tg bot stopped")
	return nil
}

func handler(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update.Message == nil {
		return
	}

	if update.Message.Text == "" {
		return
	}

	if update.Message.Chat.Type != models.ChatTypePrivate {
		return
	}

	text := "Неизвестная команда"
	if update.Message.Text == "/start" {
		text = "Добро пожаловать в NotifyHub!"
	}

	params := bot.SendMessageParams{
		ChatID: update.Message.Chat.ID,
		Text:   text,
	}

	_, err := b.SendMessage(ctx, &params)
	if err != nil {
		errorsHandler(err)
		return
	}
}

func errorsHandler(err error) {
	var (
		e      *bot.TooManyRequestsError
		netErr net.Error
	)

	switch {
	case errors.As(err, &e):
		log.Println("telegram rate limit exceeded")
	case errors.As(err, &netErr) && netErr.Timeout():
		log.Println("telegram request timeout")
	default:
		log.Println("telegram API error")
	}
}
