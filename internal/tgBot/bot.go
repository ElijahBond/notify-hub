package tgbot

import (
	"context"
	"errors"
	"log"
	"notifyhub/internal/subscriber"
	"notifyhub/internal/subscription"
	"notifyhub/internal/user"
	"time"

	"github.com/go-telegram/bot"
)

func Start(
	ctx context.Context,
	botToken string,
	userService *user.Service,
	subscriptionService *subscription.Service,
	subscriberService *subscriber.Service,
) error {
	handler := NewHandler(userService, subscriptionService, subscriberService)
	backoff := time.Second

	opts := []bot.Option{
		bot.WithErrorsHandler(errorsHandler),
		bot.WithShutdownGrace(5 * time.Second),
		bot.WithDefaultHandler(handler.Handle),
	}

	var b *bot.Bot
	var err error
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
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
