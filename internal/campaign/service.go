package campaign

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
)

type campaignRepository interface {
	Create(ctx context.Context, campaign *Campaign, hash [32]byte, idempKey string) (*Campaign, bool, error)
	GetCampaigns(ctx context.Context, userID int64) ([]Campaign, error)
	GetCampaign(ctx context.Context, userID, campID int64) (Campaign, error)
	UpdateCampaign(ctx context.Context, newCampaign Campaign) error
}

type Service struct {
	repo campaignRepository
}

func NewService(repo campaignRepository) *Service {
	return &Service{
		repo: repo,
	}
}

func (s *Service) UpdateCampaign(ctx context.Context, userID, campID int64, newMessageText string) error {
	camp, err := s.repo.GetCampaign(ctx, userID, campID)
	if err != nil {
		return fmt.Errorf("update campaign/get campaign: %w", err)
	}

	msg, err := NewMessage(camp.message.messageType, newMessageText, camp.message.fileID, camp.message.caption)
	if err != nil {
		return fmt.Errorf("update campaign/new message: %w", err)
	}

	if err = camp.UpdateMessage(msg); err != nil {
		return fmt.Errorf("update campaign/update message: %w", err)
	}

	return s.repo.UpdateCampaign(ctx, camp)
}

func (s *Service) GetCampaign(ctx context.Context, userID, campID int64) (Campaign, error) {
	return s.repo.GetCampaign(ctx, userID, campID)
}

func (s *Service) GetCampaigns(ctx context.Context, userID int64) ([]Campaign, error) {
	return s.repo.GetCampaigns(ctx, userID)
}

func (s *Service) Create(
	ctx context.Context,
	userID,
	audienceID int64,
	messageText,
	idempKey string,
) (*Campaign, bool, error) {
	msg, err := NewMessage(textType, messageText, "", "")
	if err != nil {
		return nil, false, fmt.Errorf("create new message: %w", err)
	}

	campaign, err := NewCampaign(userID, audienceID, msg)
	if err != nil {
		return nil, false, fmt.Errorf("create new campaign: %w", err)
	}

	st := struct {
		AudienceID  int64       `json:"audience_id"`
		MessageType MessageType `json:"message_type"`
		MessageText string      `json:"message_text"`
	}{
		AudienceID:  campaign.audienceID,
		MessageType: campaign.message.messageType,
		MessageText: campaign.message.text,
	}

	stByte, err := json.Marshal(st)
	if err != nil {
		return nil, false, fmt.Errorf("JSON serialize error: %w", err)
	}

	hash := sha256.Sum256(stByte)
	savedCampaign, isNew, err := s.repo.Create(ctx, campaign, hash, idempKey)
	if err != nil {
		return nil, false, fmt.Errorf("create campaign: %w", err)
	}

	return savedCampaign, isNew, nil
}
