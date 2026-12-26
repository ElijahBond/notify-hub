package campaign

import "time"

type CreateCampaignRequest struct {
	AudienceID  int64  `json:"audience_id"`
	MessageText string `json:"message_text"`
}

type UpdateCampaignRequest struct {
	MessageText string `json:"message_text"`
}

type ScheduleCampaignRequest struct {
	ScheduledAt time.Time `json:"scheduled_at"`
}

type CampaignResponse struct {
	ID             int64          `json:"id"`
	AudienceID     int64          `json:"audience_id"`
	Status         CampaignStatus `json:"status"`
	MessageType    MessageType    `json:"message_type"`
	MessageText    string         `json:"message_text"`
	MessageFileID  string         `json:"message_file_id"`
	MessageCaption string         `json:"message_caption"`
	CreatedAt      time.Time      `json:"created_at"`
	ScheduledAt    *time.Time     `json:"scheduled_at"`
	StartedAt      *time.Time     `json:"started_at"`
	DeadlineAt     *time.Time     `json:"deadline_at"`
	ClosedAt       *time.Time     `json:"closed_at"`
}

func toCampaignResponse(c *Campaign) CampaignResponse {
	dl := c.Deadline()

	return CampaignResponse{
		ID:             c.id,
		AudienceID:     c.audienceID,
		Status:         c.status,
		MessageType:    c.message.messageType,
		MessageText:    c.message.text,
		MessageFileID:  c.message.fileID,
		MessageCaption: c.message.caption,
		CreatedAt:      c.createdAt,
		ScheduledAt:    c.scheduledAt,
		StartedAt:      c.startedAt,
		DeadlineAt:     dl,
		ClosedAt:       c.closedAt,
	}
}

// scheduler

type ReadyCampaign struct {
	CampaignID  int64
	CreatorID   int64
	ScheduledAt time.Time
}

type CampaignCursor struct {
	CampaignID  int64
	ScheduledAt time.Time
}

const readyCampaignsBatchSize = 20
