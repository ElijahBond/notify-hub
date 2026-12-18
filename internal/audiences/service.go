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
}

type Service struct {
	repo audienceRepository
}

func NewService(repo audienceRepository) *Service {
	return &Service{repo: repo}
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
