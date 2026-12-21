package tgbot

import (
	"context"
	"errors"
	"log"
	"net"
	"notifyhub/internal/subscription"
	"notifyhub/internal/user"
	"strings"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type Handler struct {
	userService         *user.Service
	subscriptionService *subscription.Service
}

func NewHandler(userService *user.Service, subscriptionService *subscription.Service) *Handler {
	return &Handler{userService: userService, subscriptionService: subscriptionService}
}

func (h *Handler) Handle(ctx context.Context, b *bot.Bot, update *models.Update) {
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
	command, value, _ := strings.Cut(update.Message.Text, " ")
	switch {
	case command == "/start":
		if update.Message.From != nil {
			telegramUserID := update.Message.From.ID
			text = h.handleStart(ctx, value, telegramUserID)
		}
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

func (h *Handler) handleStart(ctx context.Context, value string, telegramUserID int64) string {
	if value == "" {
		return "Добро пожаловать в NotifyHub!"
	}

	command, token, found := strings.Cut(value, "_")
	if !found || strings.TrimSpace(token) == "" {
		return "неправильная команда"
	}

	switch command {
	case "bind":
		return h.handleBind(ctx, token, telegramUserID)
	case "sub":
		return h.handleSub(ctx, token, telegramUserID)
	}

	return "неправильная команда"
}

func (h *Handler) handleSub(ctx context.Context, token string, telegramUserID int64) string {
	err := h.subscriptionService.Subscribe(ctx, token, telegramUserID)
	if err != nil {
		switch {
		case errors.Is(err, subscription.ErrBrokenLink):
			return "Недействительная ссылка"
		case errors.Is(err, subscription.ErrLimitSubsExceed):
			return "Достигнут лимит подписчиков"
		default:
			return "Внутренняя ошибка"
		}
	}

	return "успешно подписались"
}

func (h *Handler) handleBind(ctx context.Context, token string, telegramUserID int64) string {
	err := h.userService.BindTelegram(ctx, token, telegramUserID)
	switch {
	case err == nil:
		return "Аккаунт успешно привязан"
	case errors.Is(err, user.ErrInvalidToken):
		return "Ссылка недействительна или устарела"
	case errors.Is(err, user.ErrTelegramAlreadyLinked):
		return "Этот Telegram уже привязан к другому аккаунту"
	case errors.Is(err, user.ErrUserAlreadyLinked):
		return "К вашему аккаунту уже привязан Telegram"
	default:
		return "Внутренняя ошибка, повторите позже"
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
