package user

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
)

type Role string

const (
	Demo  Role = "demo"
	Full  Role = "full"
	Admin Role = "admin"
)

func (r Role) IsValid() bool {
	if r != Demo && r != Full && r != Admin {
		return false
	}

	return true
}

var (
	ErrIncorrectName      error = errors.New("name must not be empty")
	ErrIncorrectEmail     error = errors.New("incorrect email")
	ErrIncorrectPassword  error = errors.New("incorrect password")
	ErrEmailAlreadyExists error = errors.New("email already exists")
	ErrUserNotFound       error = errors.New("user not found")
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
