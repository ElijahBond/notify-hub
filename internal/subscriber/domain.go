package subscriber

import (
	"fmt"
	"time"
)

type Subscriber struct {
	id             int64
	telegramUserID int64
	uType          Type
	isBlocked      bool
	createdAt      time.Time
}

type Type string

const (
	Real    Type = "real"
	Virtual Type = "virtual"
)

func NewSubscriber(userID int64) (*Subscriber, error) {
	if userID <= 0 {
		return nil, fmt.Errorf("user ID must be positive")
	}

	return &Subscriber{
		telegramUserID: userID,
		uType:          Real,
		isBlocked:      false,
	}, nil
}
