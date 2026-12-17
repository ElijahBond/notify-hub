package user

import "errors"

const (
	Issuer         string = "notifyhub"
	Audience       string = "notifyhub-api"
	CurrentUserKey string = "currentUserKey"
)

var (
	ErrIncorrectName      error = errors.New("name must not be empty")
	ErrIncorrectEmail     error = errors.New("incorrect email")
	ErrIncorrectPassword  error = errors.New("incorrect password")
	ErrEmailAlreadyExists error = errors.New("email already exists")
	ErrUserNotFound       error = errors.New("user not found")
	ErrInvalidCredentials error = errors.New("invalid email or password")
	ErrInvalidToken       error = errors.New("invalid token")
)

type AuthTokens struct {
	AccessToken  string
	RefreshToken string
}

type CurrentUser struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  Role   `json:"role"`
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

type Role string

const (
	Demo  Role = "demo"
	Full  Role = "full"
	Admin Role = "admin"
)
