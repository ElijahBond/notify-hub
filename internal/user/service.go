package user

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type userRepository interface {
	CreateUser(ctx context.Context, u *User) error
	SearchUserByEmail(ctx context.Context, email string) (*User, error)
	SaveRefreshToken(ctx context.Context, tokenHash [32]byte, userID int64, expiresAt time.Time) error
}

type Service struct {
	repo       userRepository
	privateKey *rsa.PrivateKey
}

type AuthTokens struct {
	AccessToken  string
	RefreshToken string
}

var ErrInvalidCredentials error = errors.New("invalid email or password")

func NewService(repo userRepository, privateKey *rsa.PrivateKey) *Service {
	return &Service{repo: repo, privateKey: privateKey}
}

func (s *Service) Login(ctx context.Context, email, password string) (AuthTokens, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return AuthTokens{}, ErrIncorrectEmail
	}

	userPtr, err := s.repo.SearchUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			checkPassword(password, dummyHash)
			return AuthTokens{}, ErrInvalidCredentials
		}
		return AuthTokens{}, fmt.Errorf("login: %w", err)
	}

	ok, err := checkPassword(password, userPtr.passwordHash)
	if err != nil {
		return AuthTokens{}, fmt.Errorf("compare hash: %w", err)
	}
	if !ok {
		return AuthTokens{}, ErrInvalidCredentials
	}

	accessToken, err := s.generateAccessToken(userPtr.id)
	if err != nil {
		return AuthTokens{}, fmt.Errorf("error generating access token: %w", err)
	}

	refreshToken := generateRefreshToken()
	refreshTokenHash := sha256.Sum256([]byte(refreshToken))

	expiresAt := time.Now().Add(7 * 24 * time.Hour)
	err = s.repo.SaveRefreshToken(ctx, refreshTokenHash, userPtr.id, expiresAt)
	if err != nil {
		return AuthTokens{}, err
	}

	return AuthTokens{AccessToken: accessToken, RefreshToken: refreshToken}, nil
}

func (s *Service) Register(ctx context.Context, name, email, password string) error {
	if strings.TrimSpace(password) == "" {
		return ErrIncorrectPassword
	}

	passHash := hashPassword(password)
	userPtr, err := NewUser(name, email, passHash)
	if err != nil {
		return fmt.Errorf("new user: %w", err)
	}
	// сохраняем
	err = s.repo.CreateUser(ctx, userPtr)
	if err != nil {
		return fmt.Errorf("register user: %w", err)
	}
	return nil
}

func (s *Service) generateAccessToken(userID int64) (string, error) {
	idString := strconv.FormatInt(userID, 10)
	timeNow := jwt.NewNumericDate(time.Now())

	claims := jwt.RegisteredClaims{
		Subject:   idString,
		Issuer:    "notifyhub",
		Audience:  []string{"notifyhub-api"},
		IssuedAt:  timeNow,
		ExpiresAt: jwt.NewNumericDate(timeNow.Add(15 * time.Minute)),
	}

	return jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(s.privateKey)
}

func generateRefreshToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
