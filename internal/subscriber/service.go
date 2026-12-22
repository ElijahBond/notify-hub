package subscriber

import (
	"context"
	"time"
)

type SubscriberRepository interface {
	UpdateBlockStatus(ctx context.Context, telegramUserID int64, isBlocked bool, eventTime time.Time, eventID int64) error
}

type Service struct {
	repo SubscriberRepository
}

func NewService(repo SubscriberRepository) *Service {
	return &Service{repo: repo}
}

func (s *Service) UpdateBlockStatus(
	ctx context.Context,
	telegramUserID int64,
	isBlocked bool,
	eventTime time.Time,
	eventID int64,
) error {
	return s.repo.UpdateBlockStatus(ctx, telegramUserID, isBlocked, eventTime, eventID)
}
