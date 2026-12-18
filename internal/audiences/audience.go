package audiences

import (
	"strings"
	"time"
)

type Audience struct {
	id          int64
	creatorID   int64
	name        string
	inviteToken string
	createdAt   time.Time
}

func NewAudience(creatorID int64, name, inviteToken string) (*Audience, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrInvalidAudienceName
	}

	if creatorID <= 0 {
		return nil, ErrInvalidCreatorID
	}

	if strings.TrimSpace(inviteToken) == "" {
		return nil, ErrInvalidAudienceToken
	}

	return &Audience{
		creatorID:   creatorID,
		name:        name,
		inviteToken: inviteToken,
	}, nil
}
