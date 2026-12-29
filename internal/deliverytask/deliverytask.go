package deliverytask

import (
	"errors"
	"strings"
	"time"
)

type DeliveryTask struct {
	id                int64
	subscriberID      int64
	campaignID        int64
	status            DeliveryStatus
	attemptCount      int
	attemptInProgress bool
	startedAt         *time.Time
	completedAt       *time.Time
	resultReason      string
}

type ClaimedTask struct {
	DeliveryTask
	LeaseToken string
}

type DeliveryStatus string

const (
	Pending    DeliveryStatus = "Pending"
	Processing DeliveryStatus = "Processing"
	Retry      DeliveryStatus = "Retry"
	Sent       DeliveryStatus = "Sent"
	Skipped    DeliveryStatus = "Skipped"
	Failed     DeliveryStatus = "Failed"
)

var (
	ErrInvalidSubscriberID   = errors.New("invalid subscriber ID")
	ErrInvalidCampaignID     = errors.New("invalid campaign ID")
	ErrInvalidDeliveryStatus = errors.New("invalid delivery status")
	ErrAttemptInProgress     = errors.New("delivery attempt already in progress")
	ErrAttemptNotStarted     = errors.New("delivery attempt not started")
	ErrInvalidTime           = errors.New("invalid time")
	ErrEmptyResultReason     = errors.New("empty result reason")
	ErrAttemptNotAllowed     = errors.New("attempt not allowed")
	ErrLeaseLost             = errors.New("lease lost")
)

func NewDeliveryTask(subscriberID, campaignID int64) (*DeliveryTask, error) {
	if subscriberID < 1 {
		return nil, ErrInvalidSubscriberID
	}

	if campaignID < 1 {
		return nil, ErrInvalidCampaignID
	}

	return &DeliveryTask{
		subscriberID: subscriberID,
		campaignID:   campaignID,
		status:       Pending,
	}, nil
}

func (t *DeliveryTask) StartProcessing(now time.Time) error {
	if t.status != Pending {
		return ErrInvalidDeliveryStatus
	}
	if now.IsZero() || (t.startedAt != nil && now.Before(*t.startedAt)) {
		return ErrInvalidTime
	}
	if t.startedAt == nil {
		t.startedAt = &now
	}
	t.status = Processing
	return nil
}

func (t *DeliveryTask) StartAttempt() error {
	if t.status != Processing {
		return ErrInvalidDeliveryStatus
	}
	if t.attemptInProgress {
		return ErrAttemptInProgress
	}
	t.attemptInProgress = true
	t.attemptCount++
	return nil
}

func (t *DeliveryTask) MarkForRetry() error {
	if t.status != Processing {
		return ErrInvalidDeliveryStatus
	}
	if !t.attemptInProgress {
		return ErrAttemptNotStarted
	}
	t.attemptInProgress = false
	t.status = Retry
	return nil
}

func (t *DeliveryTask) Requeue() error {
	if t.status != Retry {
		return ErrInvalidDeliveryStatus
	}
	t.status = Pending
	return nil
}

func (t *DeliveryTask) MarkSent(now time.Time) error {
	if t.status != Processing {
		return ErrInvalidDeliveryStatus
	}
	if !t.attemptInProgress {
		return ErrAttemptNotStarted
	}
	return t.finish(Sent, now, "")
}

func (t *DeliveryTask) Fail(now time.Time, reason string) error {
	switch t.status {
	case Pending, Processing, Retry:
		return t.finish(Failed, now, reason)
	default:
		return ErrInvalidDeliveryStatus
	}
}

func (t *DeliveryTask) Skip(now time.Time, reason string) error {
	switch t.status {
	case Pending, Processing, Retry:
		if t.attemptInProgress {
			return ErrAttemptInProgress
		}
		return t.finish(Skipped, now, reason)
	default:
		return ErrInvalidDeliveryStatus
	}
}

func (t *DeliveryTask) finish(status DeliveryStatus, now time.Time, reason string) error {
	if now.IsZero() || (t.startedAt != nil && now.Before(*t.startedAt)) {
		return ErrInvalidTime
	}
	if status != Sent && strings.TrimSpace(reason) == "" {
		return ErrEmptyResultReason
	}
	t.status = status
	t.completedAt = &now
	t.resultReason = reason
	t.attemptInProgress = false
	return nil
}
