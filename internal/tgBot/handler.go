package tgbot

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"notifyhub/internal/subscriber"
	"notifyhub/internal/subscription"
	"notifyhub/internal/user"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type Handler struct {
	userService         *user.Service
	subscriptionService *subscription.Service
	subscriberService   *subscriber.Service
}

func NewHandler(
	userService *user.Service,
	subscriptionService *subscription.Service,
	subscriberService *subscriber.Service,
) *Handler {
	return &Handler{
		userService:         userService,
		subscriptionService: subscriptionService,
		subscriberService:   subscriberService,
	}
}

func (h *Handler) Handle(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update.CallbackQuery != nil {
		h.handleCallback(ctx, b, update.CallbackQuery)
		return
	}

	if update.MyChatMember != nil {
		h.handleMyChatMember(ctx, update.MyChatMember, update.ID)
		return
	}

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
	var keyboard *models.InlineKeyboardMarkup
	command, value, _ := strings.Cut(update.Message.Text, " ")
	switch {
	case command == "/start":
		if update.Message.From != nil {
			telegramUserID := update.Message.From.ID
			text = h.handleStart(ctx, value, telegramUserID)
		}
	case command == "/subscriptions":
		if update.Message.From != nil {
			telegramUserID := update.Message.From.ID

			text, keyboard = h.handleSubscriptions(ctx, telegramUserID)
		}
	}

	params := bot.SendMessageParams{
		ChatID: update.Message.Chat.ID,
		Text:   text,
	}

	if keyboard != nil {
		params.ReplyMarkup = keyboard
	}

	_, err := b.SendMessage(ctx, &params)
	if err != nil {
		errorsHandler(err)
		return
	}
}

func (h *Handler) handleMyChatMember(ctx context.Context, member *models.ChatMemberUpdated, eventID int64) {
	if member.Chat.Type != models.ChatTypePrivate {
		return
	}

	status := member.NewChatMember.Type
	if status != models.ChatMemberTypeMember && status != models.ChatMemberTypeBanned {
		return
	}

	isBlocked := status == models.ChatMemberTypeBanned
	eventTime := time.Unix(int64(member.Date), 0).UTC()
	err := h.subscriberService.UpdateBlockStatus(ctx, member.From.ID, isBlocked, eventTime, eventID)
	if err != nil {
		log.Println("Невозможно обновить статус блокировки подписчика")
		return
	}
}

func (h *Handler) handleCallback(ctx context.Context, b *bot.Bot, query *models.CallbackQuery) {
	params := bot.AnswerCallbackQueryParams{
		CallbackQueryID: query.ID,
		ShowAlert:       false,
	}

	defer func() {
		_, err := b.AnswerCallbackQuery(ctx, &params)
		if err != nil {
			errorsHandler(err)
			return
		}
	}()

	command, subscriptionIDstr, found := strings.Cut(query.Data, "_")
	if !found || strings.TrimSpace(subscriptionIDstr) == "" {
		params.Text = "Некорректные данные кнопки"
		return
	}

	subscriptionID, err := strconv.ParseInt(subscriptionIDstr, 10, 64)
	if err != nil || subscriptionID <= 0 {
		params.Text = "Некорректные данные кнопки"
		return
	}

	switch command {
	case "unsubscribe":
		err = h.subscriptionService.Unsubscribe(ctx, subscriptionID, query.From.ID)
		if err != nil {
			params.Text = "Ошибка сервиса"
		} else {
			params.Text = "Успешная отписка"
		}
	default:
		params.Text = "Неизвестная команда"
	}

}

func (h *Handler) handleSubscriptions(ctx context.Context, telegramUserID int64) (string, *models.InlineKeyboardMarkup) {
	subscriptionsInfo, err := h.subscriptionService.GetAll(ctx, telegramUserID)
	if err != nil {
		return "Внутренняя ошибка", nil
	}

	if len(subscriptionsInfo) == 0 {
		return "У вас нет активных подписок", nil
	}

	var kbrd [][]models.InlineKeyboardButton
	for _, s := range subscriptionsInfo {
		b := models.InlineKeyboardButton{
			Text:         fmt.Sprintf("Отписаться от %s", s.AudienceName),
			CallbackData: fmt.Sprintf("unsubscribe_%d", s.ID),
		}

		kbrd = append(kbrd, []models.InlineKeyboardButton{b})
	}

	return "Ваши активные подписки", &models.InlineKeyboardMarkup{InlineKeyboard: kbrd}
}

func (h *Handler) handleStart(ctx context.Context, value string, telegramUserID int64) string {
	if value == "" {
		return "Добро пожаловать в NotifyHub!"
	}

	command, token, found := strings.Cut(value, "_")
	if !found || strings.TrimSpace(token) == "" {
		return "Неправильная команда"
	}

	switch command {
	case "bind":
		return h.handleBind(ctx, token, telegramUserID)
	case "sub":
		return h.handleSub(ctx, token, telegramUserID)
	}

	return "Неправильная команда"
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

	return "Успешно подписались"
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
