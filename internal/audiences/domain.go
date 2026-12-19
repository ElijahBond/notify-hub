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
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	InviteToken string    `json:"invite_token"`
	CreatedAt   time.Time `json:"created_at"`
}
