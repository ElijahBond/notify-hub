package user

import (
	"errors"
	"time"
)

const (
	Issuer         string = "notifyhub"
	Audience       string = "notifyhub-api"
	CurrentUserKey string = "currentUserKey"
)

var (
	ErrIncorrectName         error = errors.New("name must not be empty")
	ErrIncorrectEmail        error = errors.New("incorrect email")
	ErrIncorrectPassword     error = errors.New("incorrect password")
	ErrEmailAlreadyExists    error = errors.New("email already exists")
	ErrUserNotFound          error = errors.New("user not found")
	ErrInvalidCredentials    error = errors.New("invalid email or password")
	ErrInvalidToken          error = errors.New("invalid token")
	ErrUserAlreadyLinked     error = errors.New("user already linked")
	ErrTelegramAlreadyLinked error = errors.New("telegram already linked another user")
)

type Role string

const (
	Demo  Role = "demo"
	Full  Role = "full"
	Admin Role = "admin"
)

type AuthTokens struct {
	AccessToken  string
	RefreshToken string
}

type CurrentUser struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Role     Role   `json:"role"`
	TGLinked bool   `json:"telegram_linked"`
}

type RegisterRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type Link struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}
