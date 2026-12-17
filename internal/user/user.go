package user

import (
	"fmt"
	"net/mail"
	"strings"
	"time"
)

type User struct {
	id             int64
	name           string
	email          string
	passwordHash   string
	registeredAt   time.Time
	role           Role
	telegramUserID *int64
}

func NewUser(name, email, passwordHash string) (*User, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return nil, fmt.Errorf("new user error: %w", err)
	}

	if strings.TrimSpace(name) == "" {
		return nil, ErrIncorrectName
	}

	if strings.TrimSpace(passwordHash) == "" {
		return nil, ErrIncorrectPassword
	}

	return &User{
		name:         strings.TrimSpace(name),
		email:        email,
		passwordHash: passwordHash,
		role:         Demo,
	}, nil
}

func (r Role) IsValid() bool {
	if r != Demo && r != Full && r != Admin {
		return false
	}

	return true
}

func normalizeEmail(email string) (string, error) {
	email = strings.TrimSpace(strings.ToLower(email))

	e, err := mail.ParseAddress(email)
	if err != nil {
		return "", ErrIncorrectEmail
	}

	if email != e.Address {
		return "", ErrIncorrectEmail
	}

	return email, nil
}
