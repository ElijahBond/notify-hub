package scheduler

import (
	"context"
	"errors"
	"log"
	"notifyhub/internal/campaign"
	"time"
)

func Start(ctxApp context.Context, campaignService *campaign.Service) error {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	if err := processDueCampaigns(ctxApp, campaignService); err != nil {
		log.Printf("scheduler %v", err)
	}

	for {
		select {
		case <-ctxApp.Done():
			return nil
		case <-ticker.C:
			if err := processDueCampaigns(ctxApp, campaignService); err != nil {
				log.Printf("scheduler %v", err)
			}
		}
	}
}

func processDueCampaigns(ctx context.Context, campaignService *campaign.Service) error {
	var cursor *campaign.CampaignCursor
	currentTime := time.Now()
	for {
		camps, err := campaignService.ReadyCampaigns(ctx, cursor, currentTime)
		if err != nil {
			return err
		}
		if len(camps) == 0 {
			return nil
		}

		for _, camp := range camps {
			if ctx.Err() != nil {
				return nil
			}

			err := campaignService.StartScheduledCampaign(ctx, camp.CreatorID, camp.CampaignID)
			if err != nil {
				if errors.Is(err, campaign.ErrActiveQuotaExceeded) ||
					errors.Is(err, campaign.ErrDailyQuotaExceeded) ||
					errors.Is(err, campaign.ErrInvalidCampaignStatus) ||
					errors.Is(err, campaign.ErrCampaignNotFound) ||
					errors.Is(err, campaign.ErrInvalidTime) {
					continue
				}
				log.Printf("campaignID=%d, error: %v", camp.CampaignID, err)
			}
		}

		newCursor := campaign.CampaignCursor{
			CampaignID:  camps[len(camps)-1].CampaignID,
			ScheduledAt: camps[len(camps)-1].ScheduledAt,
		}
		cursor = &newCursor
	}
}
