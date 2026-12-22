package subscription

import (
	"context"
)

type SubscriptionRepository interface {
	Subscribe(ctx context.Context, token string, telegramUserID int64) error
	GetAll(ctx context.Context, telegramUserID int64) ([]SubscriptionInfo, error)
	Unsubscribe(ctx context.Context, subscriptionID, telegramUserID int64) error
}

type Service struct {
	repo SubscriptionRepository
}

func NewService(repo SubscriptionRepository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Unsubscribe(ctx context.Context, subscriptionID, telegramUserID int64) error {
	return s.repo.Unsubscribe(ctx, subscriptionID, telegramUserID)
}

func (s *Service) GetAll(ctx context.Context, telegramUserID int64) ([]SubscriptionInfo, error) {
	return s.repo.GetAll(ctx, telegramUserID)
}

func (s *Service) Subscribe(ctx context.Context, token string, telegramUserID int64) error {
	return s.repo.Subscribe(ctx, token, telegramUserID)
}
