package subscription

import (
	"errors"
	"fmt"
	"time"
)

type Subscription struct {
	id             int64
	subscriberID   int64
	audienceID     int64
	isActive       bool
	subscribedAt   time.Time
	unsubscribedAt *time.Time
}

type SubscriptionInfo struct {
	ID           int64
	AudienceName string
}

const demoSubscribersLimit = 50

var (
	ErrLimitSubsExceed error = errors.New("limit subscribers exceed")
	ErrBrokenLink      error = errors.New("broken link")
)

func NewSubscription(subscriberID, audienceID int64) (*Subscription, error) {
	if subscriberID <= 0 {
		return nil, fmt.Errorf("subscriberID must be positive")
	}
	if audienceID <= 0 {
		return nil, fmt.Errorf("audienceID must be positive")
	}
	return &Subscription{
		subscriberID: subscriberID,
		audienceID:   audienceID,
		isActive:     true,
	}, nil
}
