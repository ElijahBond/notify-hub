package tgbot

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"notifyhub/internal/app"
	"notifyhub/internal/audiences"
	"notifyhub/internal/campaign"
	"notifyhub/internal/subscriber"
	"notifyhub/internal/subscription"
	"notifyhub/internal/user"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type Handler struct {
	userService         *user.Service
	subscriptionService *subscription.Service
	subscriberService   *subscriber.Service
	audienceService     *audiences.Service
	campaignService     *campaign.Service

	dialogs map[int64]Dialog
	mx      sync.Mutex
}

func NewHandler(srv *app.Services) *Handler {
	dialogs := make(map[int64]Dialog)

	return &Handler{
		userService:         srv.User,
		subscriptionService: srv.Subscription,
		subscriberService:   srv.Subscriber,
		audienceService:     srv.Audience,
		campaignService:     srv.Campaign,
		dialogs:             dialogs,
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

	if update.Message.Chat.Type != models.ChatTypePrivate {
		return
	}

	if update.Message.From == nil {
		return
	}

	h.mx.Lock()
	dialog, found := h.dialogs[update.Message.From.ID]
	h.mx.Unlock()

	text := "Неизвестная команда"
	var keyboard *models.InlineKeyboardMarkup
	command, value, _ := strings.Cut(update.Message.Text, " ")
	switch {
	case command == "/start":
		if value == "" {
			h.mx.Lock()
			delete(h.dialogs, update.Message.From.ID)
			h.mx.Unlock()
		}

		telegramUserID := update.Message.From.ID
		text, keyboard = h.handleStart(ctx, value, telegramUserID)

	case command == "/subscriptions":
		telegramUserID := update.Message.From.ID
		text, keyboard = h.handleSubscriptions(ctx, telegramUserID)
	case found && dialog.State == WaitingMessage:
		msg, err := parseCampaignMessage(update.Message)
		if err != nil {
			if errors.Is(err, campaign.ErrUnknownType) {
				text = "Этот тип сообщения не поддерживается"
				break
			}
			text = "Не удалось обработать сообщение. Попробуйте отправить его ещё раз"
			log.Printf("parseCampaignMessage: %v", err)
			break
		}

		h.mx.Lock()
		m := h.dialogs[update.Message.From.ID]
		if m.QueryID != dialog.QueryID || m.State != WaitingMessage {
			text = "Диалог уже изменился. Следуйте последним инструкциям бота"
			h.mx.Unlock()
			break
		}

		m.Message = msg
		m.MessageID = update.Message.ID
		m.State = WaitingConfirmation
		h.dialogs[update.Message.From.ID] = m

		h.mx.Unlock()

		button := models.InlineKeyboardButton{
			Text:         "Создать черновик",
			CallbackData: m.confirmationData(),
		}

		copyParams := bot.CopyMessageParams{
			ChatID:      update.Message.Chat.ID,
			FromChatID:  update.Message.Chat.ID,
			MessageID:   update.Message.ID,
			ReplyMarkup: models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{button}}},
		}

		_, err = b.CopyMessage(ctx, &copyParams)
		if err != nil {
			errorsHandler(err)

			h.mx.Lock()
			m = h.dialogs[update.Message.From.ID]
			if m.QueryID != dialog.QueryID || m.State != WaitingConfirmation || m.MessageID != update.Message.ID {
				text = "Диалог уже изменился. Следуйте последним инструкциям бота"
				h.mx.Unlock()
				break
			}
			m.State = WaitingMessage
			m.Message = campaign.Message{}
			m.MessageID = 0
			h.dialogs[update.Message.From.ID] = m

			h.mx.Unlock()

			text = "Не удалось показать предварительный просмотр. Пожалуйста, отправьте сообщение ещё раз"
			break
		}

		return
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

	switch {
	case query.Data == "subscriptions":
		text, keyboard := h.handleSubscriptions(ctx, query.From.ID)

		sendParams := bot.SendMessageParams{
			ChatID: query.From.ID,
			Text:   text,
		}

		if keyboard != nil {
			sendParams.ReplyMarkup = keyboard
		}
		_, err := b.SendMessage(ctx, &sendParams)
		if err != nil {
			errorsHandler(err)
			return
		}
	case query.Data == "create_campaign":
		userID, err := h.userService.GetUserIDByTelegramID(ctx, query.From.ID)
		if err != nil {
			if errors.Is(err, user.ErrUserNotFound) {
				params.Text = "Сначала привяжите Telegram-аккаунт в веб-панели NotifyHub"
				return
			}
			log.Printf("GetUserIDByTelegramID: %v", err)
			params.Text = "Ошибка сервиса"
			return
		}

		audiences, err := h.audienceService.GetAudiences(ctx, userID)
		if err != nil {
			log.Printf("userID=%d, getAudiences: %v", userID, err)
			params.Text = "Ошибка сервиса"
			return
		}
		if len(audiences) == 0 {
			params.Text = "Сначала создайте аудиторию в веб-панели"
			return
		}

		keyboard := models.InlineKeyboardMarkup{}
		for _, a := range audiences {
			keyboard.InlineKeyboard = append(keyboard.InlineKeyboard, []models.InlineKeyboardButton{{Text: a.Name(), CallbackData: fmt.Sprintf("audience_%d", a.ID())}})
		}

		sendParams := bot.SendMessageParams{
			ChatID:      query.From.ID,
			Text:        "Выберите аудиторию для рассылки",
			ReplyMarkup: keyboard,
		}

		_, err = b.SendMessage(ctx, &sendParams)
		if err != nil {
			params.Text = "Ошибка сервиса"
			errorsHandler(err)
			return
		}
	case strings.HasPrefix(query.Data, "unsubscribe_"):
		_, subscriptionIDstr, found := strings.Cut(query.Data, "_")
		if !found || strings.TrimSpace(subscriptionIDstr) == "" {
			params.Text = "Некорректные данные кнопки"
			return
		}
		subscriptionID, err := strconv.ParseInt(subscriptionIDstr, 10, 64)
		if err != nil || subscriptionID <= 0 {
			params.Text = "Некорректные данные кнопки"
			return
		}
		err = h.subscriptionService.Unsubscribe(ctx, subscriptionID, query.From.ID)
		if err != nil {
			params.Text = "Ошибка сервиса"
		} else {
			params.Text = "Успешная отписка"
		}
	case strings.HasPrefix(query.Data, "audience_"):
		_, audienceIDstr, found := strings.Cut(query.Data, "_")
		if !found || strings.TrimSpace(audienceIDstr) == "" {
			params.Text = "Некорректные данные кнопки"
			return
		}
		audienceID, err := strconv.ParseInt(audienceIDstr, 10, 64)
		if err != nil || audienceID <= 0 {
			params.Text = "Некорректные данные кнопки"
			return
		}

		userID, err := h.userService.GetUserIDByTelegramID(ctx, query.From.ID)
		if err != nil {
			if errors.Is(err, user.ErrUserNotFound) {
				params.Text = "Сначала привяжите Telegram-аккаунт в веб-панели NotifyHub"
				return
			}
			log.Printf("GetUserIDByTelegramID: %v", err)
			params.Text = "Ошибка сервиса"
			return
		}

		audience, err := h.audienceService.GetAudience(ctx, userID, audienceID)
		if err != nil {
			if errors.Is(err, audiences.ErrAudienceNotFound) {
				params.Text = "Аудитория не найдена"
				return
			}
			log.Printf("userID=%d, getAudience: %v", userID, err)
			params.Text = "Ошибка сервиса"
			return
		}

		h.mx.Lock()
		h.dialogs[query.From.ID] = Dialog{
			AudienceID: audience.ID(),
			State:      WaitingMessage,
			QueryID:    query.ID,
		}
		h.mx.Unlock()

		sendParams := bot.SendMessageParams{
			ChatID: query.From.ID,
			Text:   fmt.Sprintf("Вы выбрали аудиторию: %s\nОтправьте сообщение для рассылки", audience.Name()),
		}

		_, err = b.SendMessage(ctx, &sendParams)
		if err != nil {
			h.clearDialog(query.From.ID, query.ID)

			params.Text = "Ошибка сервиса"
			errorsHandler(err)
			return
		}
	case strings.HasPrefix(query.Data, "confirm_campaign:"):
		h.mx.Lock()
		dialog, found := h.dialogs[query.From.ID]
		h.mx.Unlock()
		if !found || dialog.State != WaitingConfirmation || dialog.confirmationData() != query.Data {
			params.Text = "Подтверждение устарело"
			return
		}

		queryID := dialog.QueryID
		idempKey := fmt.Sprintf("tg:%s", queryID)
		userID, err := h.userService.GetUserIDByTelegramID(ctx, query.From.ID)
		if err != nil {
			if errors.Is(err, user.ErrUserNotFound) {
				params.Text = "Сначала привяжите Telegram-аккаунт в веб-панели NotifyHub"
				return
			}
			log.Printf("GetUserIDByTelegramID: %v", err)
			params.Text = "Ошибка сервиса"
			return
		}

		camp, _, err := h.campaignService.Create(ctx, userID, dialog.AudienceID, dialog.Message, idempKey)
		if err != nil {
			switch {
			case errors.Is(err, campaign.ErrAudienceNotFound):
				h.clearDialog(query.From.ID, queryID)
				params.Text = "Аудитория больше недоступна. Начните создание рассылки заново"
			case errors.Is(err, campaign.ErrIdempotencyConflict):
				h.clearDialog(query.From.ID, queryID)
				params.Text = "Подтверждение устарело. Начните создание рассылки заново"
			default:
				log.Printf("confirm_campaign/create campaign: %v", err)
				params.Text = "Не удалось создать черновик. Повторите попытку позже"
			}
			return
		}

		if !h.clearDialog(query.From.ID, queryID) {
			params.Text = "Рассылка уже сохранена. Проверьте её в веб-панели"
			return
		}

		startButton := models.InlineKeyboardButton{
			Text:         "Запустить сейчас",
			CallbackData: fmt.Sprintf("start_campaign:%d", camp.ID()),
		}
		keepDraft := models.InlineKeyboardButton{
			Text:         "Оставить черновиком",
			CallbackData: "keep_draft",
		}

		keyboard := models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{startButton}, {keepDraft}}}
		sendParams := bot.SendMessageParams{
			ChatID:      query.From.ID,
			Text:        "Черновик создан. Запустить рассылку сейчас или оставить её для дальнейшего управления через веб-панель?",
			ReplyMarkup: keyboard,
		}

		_, err = b.SendMessage(ctx, &sendParams)
		if err != nil {
			params.Text = "Черновик сохранён. Управлять рассылкой можно через веб-панель"
			errorsHandler(err)
			return
		}
	case query.Data == "keep_draft":
		params.Text = "Черновик сохранён. Управлять рассылкой можно через веб-панель"
		finishCampaignChoice(ctx, b, query, params.Text)
	case strings.HasPrefix(query.Data, "start_campaign:"):
		campaignID, err := strconv.ParseInt(strings.TrimPrefix(query.Data, "start_campaign:"), 10, 64)
		if err != nil || campaignID <= 0 {
			params.Text = "Некорректные данные кнопки"
			return
		}
		userID, err := h.userService.GetUserIDByTelegramID(ctx, query.From.ID)
		if err != nil {
			if errors.Is(err, user.ErrUserNotFound) {
				params.Text = "Сначала привяжите Telegram-аккаунт в веб-панели NotifyHub"
				return
			}
			log.Printf("start_campaign/get user: %v", err)
			params.Text = "Ошибка сервиса. Повторите попытку позже"
			return
		}
		_, err = h.campaignService.StartCampaign(ctx, userID, campaignID)
		switch {
		case err == nil:
			params.Text = "Рассылка запущена"
		case errors.Is(err, campaign.ErrCampaignNotFound):
			params.Text = "Рассылка не найдена"
		case errors.Is(err, campaign.ErrInvalidCampaignStatus):
			params.Text = "Рассылка уже не в черновиках. Проверьте статус в веб-панели"
		case errors.Is(err, campaign.ErrAudienceIsEmpty):
			params.Text = "В аудитории нет активных подписчиков. Черновик сохранён"
			return
		case errors.Is(err, campaign.ErrActiveQuotaExceeded):
			params.Text = "Достигнут лимит активных рассылок. Повторите попытку позже"
			return
		case errors.Is(err, campaign.ErrDailyQuotaExceeded):
			params.Text = "Достигнут суточный лимит запусков. Повторите попытку завтра"
			return
		default:
			log.Printf("start_campaign: %v", err)
			params.Text = "Не удалось подтвердить запуск. Проверьте статус в веб-панели"
			return
		}
		finishCampaignChoice(ctx, b, query, params.Text)
	default:
		params.Text = "Неизвестная команда"
	}

}

func (h *Handler) clearDialog(telegramID int64, queryID string) bool {
	h.mx.Lock()
	defer h.mx.Unlock()
	d, ok := h.dialogs[telegramID]
	if !ok || d.QueryID != queryID {
		return false
	}
	delete(h.dialogs, telegramID)
	return true
}

func finishCampaignChoice(ctx context.Context, b *bot.Bot, query *models.CallbackQuery, text string) {
	msg := query.Message.Message
	if msg == nil || msg.Chat.Type != models.ChatTypePrivate || msg.Chat.ID != query.From.ID {
		return
	}
	_, err := b.EditMessageText(ctx, &bot.EditMessageTextParams{
		ChatID: msg.Chat.ID, MessageID: msg.ID, Text: text,
	})
	if err != nil {
		errorsHandler(err)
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

func (h *Handler) handleStart(ctx context.Context, value string, telegramUserID int64) (string, *models.InlineKeyboardMarkup) {
	if value == "" {
		buttonSubscriptions := models.InlineKeyboardButton{
			Text:         "Мои подписки",
			CallbackData: "subscriptions",
		}

		keyboard := models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{buttonSubscriptions}}}

		_, err := h.userService.GetUserIDByTelegramID(ctx, telegramUserID)
		if err != nil {
			if errors.Is(err, user.ErrUserNotFound) {
				return "Добро пожаловать в NotifyHub!", &keyboard
			}
			return "Внутренняя ошибка", nil
		}

		buttonCreateCampaign := models.InlineKeyboardButton{
			Text:         "Создать рассылку",
			CallbackData: "create_campaign",
		}

		keyboard.InlineKeyboard = append(keyboard.InlineKeyboard, []models.InlineKeyboardButton{buttonCreateCampaign})

		return "Добро пожаловать в NotifyHub!", &keyboard
	}

	command, token, found := strings.Cut(value, "_")
	if !found || strings.TrimSpace(token) == "" {
		return "Неправильная команда", nil
	}

	switch command {
	case "bind":
		return h.handleBind(ctx, token, telegramUserID), nil
	case "sub":
		return h.handleSub(ctx, token, telegramUserID), nil
	}

	return "Неправильная команда", nil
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

func parseCampaignMessage(msg *models.Message) (campaign.Message, error) {
	var (
		msgType campaign.MessageType
		fileID  string
	)
	switch {
	case strings.TrimSpace(msg.Text) != "":
		msgType = campaign.TextType
	case len(msg.Photo) > 0:
		msgType = campaign.PhotoType
		fileID = msg.Photo[len(msg.Photo)-1].FileID
	case msg.Video != nil:
		msgType = campaign.VideoType
		fileID = msg.Video.FileID
	case msg.VideoNote != nil:
		msgType = campaign.VideoNoteType
		fileID = msg.VideoNote.FileID
	case msg.Voice != nil:
		msgType = campaign.VoiceType
		fileID = msg.Voice.FileID
	case msg.Audio != nil:
		msgType = campaign.AudioType
		fileID = msg.Audio.FileID
	case msg.Animation != nil:
		msgType = campaign.AnimationType
		fileID = msg.Animation.FileID
	case msg.Document != nil:
		msgType = campaign.DocumentType
		fileID = msg.Document.FileID
	}

	return campaign.NewMessage(msgType, msg.Text, fileID, msg.Caption)
}
