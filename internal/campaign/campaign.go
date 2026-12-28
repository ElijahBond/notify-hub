package campaign

import (
	"errors"
	"strings"
	"time"
)

type Campaign struct {
	id          int64
	creatorID   int64
	audienceID  int64
	status      CampaignStatus
	message     Message
	createdAt   time.Time
	scheduledAt *time.Time
	startedAt   *time.Time
	closedAt    *time.Time
}

type Message struct {
	messageType MessageType
	text        string
	fileID      string
	caption     string
}

type MessageType string

const (
	TextType      MessageType = "text"
	PhotoType     MessageType = "photo"
	VideoType     MessageType = "video"
	VideoNoteType MessageType = "video_note"
	VoiceType     MessageType = "voice"
	AudioType     MessageType = "audio"
	DocumentType  MessageType = "document"
	AnimationType MessageType = "animation"
)

type CampaignStatus string

const (
	Draft           CampaignStatus = "Draft"
	Scheduled       CampaignStatus = "Scheduled"
	Active          CampaignStatus = "Active"
	Completed       CampaignStatus = "Completed"
	Cancelled       CampaignStatus = "Cancelled"
	DemoActiveQuota                = 2
	DemoDailyQuota                 = 5
)

var (
	ErrTextRequired          = errors.New("text required")
	ErrFileIDForbidden       = errors.New("file ID forbidden")
	ErrCaptionForbidden      = errors.New("caption forbidden")
	ErrTextForbidden         = errors.New("text forbidden")
	ErrFileIDRequired        = errors.New("file ID required")
	ErrUnknownType           = errors.New("unknown message type")
	ErrCreatorID             = errors.New("creator ID must be positive")
	ErrAudienceID            = errors.New("audience ID must be positive")
	ErrEmptyMessage          = errors.New("message is empty")
	ErrInvalidCampaignStatus = errors.New("invalid campaign status")
	ErrInvalidTime           = errors.New("invalid time")
	ErrIdempotencyConflict   = errors.New("idempotency conflict")
	ErrAudienceNotFound      = errors.New("audience not found")
	ErrCampaignNotFound      = errors.New("campaign not found")
	ErrActiveQuotaExceeded   = errors.New("active quota exceeded")
	ErrDailyQuotaExceeded    = errors.New("daily quota exceeded")
	ErrAudienceIsEmpty       = errors.New("audience is empty")
)

func NewCampaign(
	creatorID int64,
	audienceID int64,
	message Message,
) (*Campaign, error) {
	if creatorID <= 0 {
		return nil, ErrCreatorID
	}
	if audienceID <= 0 {
		return nil, ErrAudienceID
	}
	if message == (Message{}) {
		return nil, ErrEmptyMessage
	}

	return &Campaign{
		creatorID:  creatorID,
		audienceID: audienceID,
		message:    message,
		status:     Draft,
	}, nil
}

func (c *Campaign) UpdateMessage(newMessage Message) error {
	if c.status != Draft && c.status != Scheduled {
		return ErrInvalidCampaignStatus
	}

	if newMessage == (Message{}) {
		return ErrEmptyMessage
	}

	c.message = newMessage
	return nil
}

func (c *Campaign) Schedule(currentTime, scheduledAt time.Time) error {
	if c.status != Draft {
		return ErrInvalidCampaignStatus
	}

	if !scheduledAt.After(currentTime) {
		return ErrInvalidTime
	}

	c.scheduledAt = &scheduledAt
	c.status = Scheduled
	return nil
}

func (c *Campaign) Unschedule() error {
	if c.status != Scheduled {
		return ErrInvalidCampaignStatus
	}

	c.scheduledAt = nil
	c.status = Draft
	return nil
}

func (c *Campaign) Reschedule(currentTime, newScheduledAt time.Time) error {
	if c.status != Scheduled {
		return ErrInvalidCampaignStatus
	}

	if !newScheduledAt.After(currentTime) {
		return ErrInvalidTime
	}

	c.scheduledAt = &newScheduledAt
	return nil
}

func (c *Campaign) Start(currentTime time.Time) error {
	if c.status != Draft && c.status != Scheduled {
		return ErrInvalidCampaignStatus
	}

	if currentTime.Before(c.createdAt) {
		return ErrInvalidTime
	}

	if c.status == Scheduled && c.scheduledAt.After(currentTime) {
		return ErrInvalidTime
	}

	c.status = Active
	c.startedAt = &currentTime
	return nil
}

func (c *Campaign) Cancel(currentTime time.Time) error {
	if c.status != Draft && c.status != Scheduled && c.status != Active {
		return ErrInvalidCampaignStatus
	}

	if c.status == Active && currentTime.Before(*c.startedAt) {
		return ErrInvalidTime
	}

	if currentTime.Before(c.createdAt) {
		return ErrInvalidTime
	}

	c.status = Cancelled
	c.closedAt = &currentTime
	return nil
}

func (c *Campaign) Complete(currentTime time.Time) error {
	if c.status != Active {
		return ErrInvalidCampaignStatus
	}

	if currentTime.Before(*c.startedAt) {
		return ErrInvalidTime
	}

	c.status = Completed
	c.closedAt = &currentTime
	return nil
}

func (c *Campaign) Deadline() *time.Time {
	if c.startedAt == nil {
		return nil
	}

	t := c.startedAt.Add(12 * time.Hour)
	return &t
}

func NewMessage(
	messageType MessageType,
	text string,
	fileID string,
	caption string,
) (Message, error) {
	// normalization
	fileID = strings.TrimSpace(fileID)
	if strings.TrimSpace(text) == "" {
		text = ""
	}
	if strings.TrimSpace(caption) == "" {
		caption = ""
	}

	// validation
	switch messageType {
	case TextType:
		if text == "" {
			return Message{}, ErrTextRequired
		}
		if fileID != "" {
			return Message{}, ErrFileIDForbidden
		}
		if caption != "" {
			return Message{}, ErrCaptionForbidden
		}

	case PhotoType, VideoType, VoiceType, AudioType, DocumentType, AnimationType:
		if text != "" {
			return Message{}, ErrTextForbidden
		}
		if fileID == "" {
			return Message{}, ErrFileIDRequired
		}
	case VideoNoteType:
		if text != "" {
			return Message{}, ErrTextForbidden
		}
		if caption != "" {
			return Message{}, ErrCaptionForbidden
		}
		if fileID == "" {
			return Message{}, ErrFileIDRequired
		}
	default:
		return Message{}, ErrUnknownType
	}

	return Message{
		messageType: messageType,
		text:        text,
		fileID:      fileID,
		caption:     caption,
	}, nil
}

func (c *Campaign) ID() int64 {
	return c.id
}
