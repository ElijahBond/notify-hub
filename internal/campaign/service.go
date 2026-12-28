package campaign

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"
)

type campaignRepository interface {
	Create(ctx context.Context, campaign *Campaign, hash [32]byte, idempKey string) (*Campaign, bool, error)
	GetCampaigns(ctx context.Context, userID int64) ([]Campaign, error)
	GetCampaign(ctx context.Context, userID, campID int64) (Campaign, error)
	UpdateCampaign(ctx context.Context, newCampaign Campaign) error
	ScheduleCampaign(ctx context.Context, newCamp Campaign) (Campaign, error)
	RescheduleCampaign(ctx context.Context, newCamp Campaign) (Campaign, error)
	UnscheduleCampaign(ctx context.Context, newCamp Campaign) (Campaign, error)
	CancelCampaign(ctx context.Context, newCamp Campaign) (Campaign, error)
	StartCampaign(ctx context.Context, newCamp Campaign) (Campaign, error)
	ReadyCampaigns(ctx context.Context, cursor *CampaignCursor, currentTime time.Time) ([]ReadyCampaign, error)
}

type Service struct {
	repo campaignRepository
}

func NewService(repo campaignRepository) *Service {
	return &Service{
		repo: repo,
	}
}

func (s *Service) ReadyCampaigns(ctx context.Context, cursor *CampaignCursor, currentTime time.Time) ([]ReadyCampaign, error) {
	return s.repo.ReadyCampaigns(ctx, cursor, currentTime)
}

func (s *Service) StartScheduledCampaign(ctx context.Context, userID, campID int64) error {
	camp, err := s.repo.GetCampaign(ctx, userID, campID)
	if err != nil {
		return fmt.Errorf("start scheduled campaign/get campaign: %w", err)
	}

	if camp.status != Scheduled {
		return ErrInvalidCampaignStatus
	}

	_, err = s.repo.StartCampaign(ctx, camp)
	if err != nil {
		return fmt.Errorf("start campaign/save changes: %w", err)
	}

	return nil
}

func (s *Service) StartCampaign(ctx context.Context, userID, campID int64) (Campaign, error) {
	camp, err := s.repo.GetCampaign(ctx, userID, campID)
	if err != nil {
		return Campaign{}, fmt.Errorf("start campaign/get campaign: %w", err)
	}

	if camp.status != Draft {
		return Campaign{}, ErrInvalidCampaignStatus
	}

	currentCamp, err := s.repo.StartCampaign(ctx, camp)
	if err != nil {
		return Campaign{}, fmt.Errorf("start campaign/save changes: %w", err)
	}

	return currentCamp, nil
}

func (s *Service) CancelCampaign(ctx context.Context, userID, campID int64) (Campaign, error) {
	camp, err := s.repo.GetCampaign(ctx, userID, campID)
	if err != nil {
		return Campaign{}, fmt.Errorf("cancel campaign/get campaign: %w", err)
	}

	if err = camp.Cancel(time.Now()); err != nil {
		return Campaign{}, fmt.Errorf("cancel campaign/validate transition: %w", err)
	}

	currentCamp, err := s.repo.CancelCampaign(ctx, camp)
	if err != nil {
		return Campaign{}, fmt.Errorf("cancel campaign/save changes: %w", err)
	}

	return currentCamp, nil
}

func (s *Service) UnscheduleCampaign(ctx context.Context, userID, campID int64) (Campaign, error) {
	camp, err := s.repo.GetCampaign(ctx, userID, campID)
	if err != nil {
		return Campaign{}, fmt.Errorf("unschedule campaign/get campaign: %w", err)
	}

	if err = camp.Unschedule(); err != nil {
		return Campaign{}, fmt.Errorf("unschedule campaign/validate transition: %w", err)
	}

	currentCamp, err := s.repo.UnscheduleCampaign(ctx, camp)
	if err != nil {
		return Campaign{}, fmt.Errorf("unschedule campaign/save changes: %w", err)
	}

	return currentCamp, nil
}

func (s *Service) RescheduleCampaign(ctx context.Context, userID, campID int64, scheduledAt time.Time) (Campaign, error) {
	camp, err := s.repo.GetCampaign(ctx, userID, campID)
	if err != nil {
		return Campaign{}, fmt.Errorf("reschedule campaign/get campaign: %w", err)
	}

	if err = camp.Reschedule(time.Now(), scheduledAt); err != nil {
		return Campaign{}, fmt.Errorf("reschedule campaign/validate transition: %w", err)
	}

	currentCamp, err := s.repo.RescheduleCampaign(ctx, camp)
	if err != nil {
		return Campaign{}, fmt.Errorf("reschedule campaign/save changes: %w", err)
	}

	return currentCamp, nil
}

func (s *Service) ScheduleCampaign(ctx context.Context, userID, campID int64, scheduledAt time.Time) (Campaign, error) {
	camp, err := s.repo.GetCampaign(ctx, userID, campID)
	if err != nil {
		return Campaign{}, fmt.Errorf("schedule campaign/get campaign: %w", err)
	}

	if err = camp.Schedule(time.Now(), scheduledAt); err != nil {
		return Campaign{}, fmt.Errorf("schedule campaign/validate transition: %w", err)
	}

	currentCamp, err := s.repo.ScheduleCampaign(ctx, camp)
	if err != nil {
		return Campaign{}, fmt.Errorf("schedule campaign/save changes: %w", err)
	}

	return currentCamp, nil
}

func (s *Service) UpdateCampaign(ctx context.Context, userID, campID int64, newMessageText string) error {
	camp, err := s.repo.GetCampaign(ctx, userID, campID)
	if err != nil {
		return fmt.Errorf("update campaign: %w", err)
	}

	if camp.message.messageType != TextType {
		return ErrTextForbidden
	}
	msg, err := NewMessage(TextType, newMessageText, "", "")
	if err != nil {
		return fmt.Errorf("update campaign: %w", err)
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
	msg Message,
	idempKey string,
) (*Campaign, bool, error) {
	campaign, err := NewCampaign(userID, audienceID, msg)
	if err != nil {
		return nil, false, fmt.Errorf("create new campaign: %w", err)
	}

	st := struct {
		AudienceID  int64       `json:"audience_id"`
		MessageType MessageType `json:"message_type"`
		MessageText string      `json:"message_text"`
		FileID      string      `json:"file_id,omitempty"`
		Caption     string      `json:"caption,omitempty"`
	}{
		AudienceID:  campaign.audienceID,
		MessageType: campaign.message.messageType,
		MessageText: campaign.message.text,
		FileID:      msg.fileID,
		Caption:     msg.caption,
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
