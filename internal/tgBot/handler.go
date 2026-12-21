package tgbot

import (
	"context"
	"errors"
	"log"
	"net"
	"notifyhub/internal/user"
	"strings"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type Handler struct {
	userService *user.Service
}

func NewHandler(userService *user.Service) *Handler {
	return &Handler{userService: userService}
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
	command, value, found := strings.Cut(update.Message.Text, " ")
	switch {
	case command == "/start" && !found:
		text = "Добро пожаловать в NotifyHub!"
	case command == "/start" && found:
		token, isBind := strings.CutPrefix(value, "bind_")
		if isBind && token != "" {
			if update.Message.From != nil {
				telegramUserID := update.Message.From.ID
				err := h.userService.BindTelegram(ctx, token, telegramUserID)
				switch {
				case err == nil:
					text = "Аккаунт успешно привязан"
				case errors.Is(err, user.ErrInvalidToken):
					text = "Ссылка недействительна или устарела"
				case errors.Is(err, user.ErrTelegramAlreadyLinked):
					text = "Этот Telegram уже привязан к другому аккаунту"
				case errors.Is(err, user.ErrUserAlreadyLinked):
					text = "К вашему аккаунту уже привязан Telegram"
				default:
					text = "Внутренняя ошибка, повторите позже"
				}
			}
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
