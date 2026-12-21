package subscription

import (
	"context"
)

type SubscriptionRepository interface {
	Subscribe(ctx context.Context, token string, telegramUserID int64) error
}

type Service struct {
	repo SubscriptionRepository
}

func NewService(repo SubscriptionRepository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Subscribe(ctx context.Context, token string, telegramUserID int64) error {
	return s.repo.Subscribe(ctx, token, telegramUserID)
}
