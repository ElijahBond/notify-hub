package tgbot

import (
	"fmt"
	"notifyhub/internal/campaign"
)

type DialogState string

const (
	WaitingAudience     DialogState = "WaitingAudience"
	WaitingMessage      DialogState = "WaitingMessage"
	WaitingConfirmation DialogState = "WaitingConfirmation"
)

type Dialog struct {
	AudienceID int64
	Message    campaign.Message
	State      DialogState
	QueryID    string
	MessageID  int
}

// После таймаута CopyMessage предыдущая кнопка может остаться в чате.
func (d Dialog) confirmationData() string {
	return fmt.Sprintf("confirm_campaign:%s:%d", d.QueryID, d.MessageID)
}
