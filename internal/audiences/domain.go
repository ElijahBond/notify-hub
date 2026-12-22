package audiences

import (
	"errors"
	"time"
)

var (
	ErrInvalidAudienceName    error = errors.New("invalid audience name")
	ErrInvalidCreatorID       error = errors.New("invalid audience creator id")
	ErrInvalidAudienceToken   error = errors.New("invalid audience token")
	ErrExceededAudienceAmount error = errors.New("exceeded audience amount")
	ErrAudienceNotFound       error = errors.New("audience not found")
)

const (
	maxAudience int = 5
)

type CreateAudienceRequest struct {
	Name string `json:"name"`
}

type AudienceResponse struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	InviteURL string    `json:"invite_url"`
	CreatedAt time.Time `json:"created_at"`
}

type SubscribersResponse struct {
	Count       int              `json:"count"`
	Subscribers []SubscriberInfo `json:"subscribers"`
}

type SubscriberInfo struct {
	ID           int64     `json:"id"`
	SubscribedAt time.Time `json:"subscribed_at"`
}
