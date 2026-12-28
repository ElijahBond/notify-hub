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
	name, err := validateName(name)
	if err != nil {
		return nil, err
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

func (a *Audience) ID() int64 {
	return a.id
}

func (a *Audience) Name() string {
	return a.name
}

func (a *Audience) Rename(newName string) error {
	newName, err := validateName(newName)
	if err != nil {
		return err
	}

	a.name = newName
	return nil
}

func validateName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", ErrInvalidAudienceName
	}
	return name, nil
}
