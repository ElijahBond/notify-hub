package audiences

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
)

type audienceRepository interface {
	Create(ctx context.Context, audience *Audience) (*Audience, error)
	GetAudiences(ctx context.Context, user_id int64) ([]Audience, error)
	GetAudience(ctx context.Context, userID, audienceID int64) (Audience, error)
	RenameAudience(ctx context.Context, userID, audienceID int64, newName string) (Audience, error)
	GetSubscribers(ctx context.Context, creatorID, audienceID int64) ([]SubscriberInfo, error)
}

type Service struct {
	repo        audienceRepository
	botUsername string
}

func NewService(repo audienceRepository, botUsername string) *Service {
	return &Service{
		repo:        repo,
		botUsername: botUsername,
	}
}

func (s *Service) GetSubscribers(ctx context.Context, creatorID, audienceID int64) ([]SubscriberInfo, error) {
	return s.repo.GetSubscribers(ctx, creatorID, audienceID)
}

func (s *Service) CreateSubscriptionLink(token string) string {
	return fmt.Sprintf("https://t.me/%v?start=sub_%v", s.botUsername, token)
}

func (s *Service) RenameAudience(ctx context.Context, userID, audienceID int64, newName string) (Audience, error) {
	newName, err := validateName(newName)
	if err != nil {
		return Audience{}, err
	}

	return s.repo.RenameAudience(ctx, userID, audienceID, newName)
}

func (s *Service) GetAudience(ctx context.Context, userID, audienceID int64) (Audience, error) {
	return s.repo.GetAudience(ctx, userID, audienceID)
}

func (s *Service) GetAudiences(ctx context.Context, userID int64) ([]Audience, error) {
	return s.repo.GetAudiences(ctx, userID)
}

func (s *Service) Create(ctx context.Context, creatorID int64, audienceName string) (*Audience, error) {
	inviteToken := generateToken()

	audience, err := NewAudience(creatorID, audienceName, inviteToken)
	if err != nil {
		return nil, fmt.Errorf("create new audience: %w", err)
	}
	return s.repo.Create(ctx, audience)
}

func generateToken() string {
	s := make([]byte, 32)
	rand.Read(s)

	return base64.RawURLEncoding.EncodeToString(s)
}
