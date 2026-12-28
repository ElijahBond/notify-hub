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
	RotateRefreshToken(ctx context.Context, oldHash, newHash [32]byte, expiresAt time.Time) (int64, error)
	GetUserByID(ctx context.Context, userID int64) (*CurrentUser, error)
	DeleteRefreshToken(ctx context.Context, hash [32]byte) error
	CreateLink(ctx context.Context, userID int64, tokenHash [32]byte) (time.Time, error)
	BindTelegram(ctx context.Context, tokenHash [32]byte, telegramUserID int64) error
	GetUserIDByTelegramID(ctx context.Context, telegramUserID int64) (int64, error)
}

type Service struct {
	repo        userRepository
	privateKey  *rsa.PrivateKey
	botUsername string
}

func NewService(repo userRepository, privateKey *rsa.PrivateKey, botUsername string) *Service {
	return &Service{
		repo:        repo,
		privateKey:  privateKey,
		botUsername: botUsername,
	}
}

func (s *Service) GetUserIDByTelegramID(ctx context.Context, telegramUserID int64) (int64, error) {
	return s.repo.GetUserIDByTelegramID(ctx, telegramUserID)
}

func (s *Service) BindTelegram(ctx context.Context, token string, telegramUserID int64) error {
	tokenHash := sha256.Sum256([]byte(token))
	return s.repo.BindTelegram(ctx, tokenHash, telegramUserID)
}

func (s *Service) CreateLink(ctx context.Context, userID int64) (Link, error) {
	token := generateToken()
	tokenHash := sha256.Sum256([]byte(token))

	expiresAt, err := s.repo.CreateLink(ctx, userID, tokenHash)
	if err != nil {
		return Link{}, err
	}

	url := fmt.Sprintf("https://t.me/%s?start=bind_%s", s.botUsername, token)
	return Link{URL: url, ExpiresAt: expiresAt}, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	refreshTokenHash := sha256.Sum256([]byte(refreshToken))
	return s.repo.DeleteRefreshToken(ctx, refreshTokenHash)
}

func (s *Service) GetUser(ctx context.Context, userID int64) (*CurrentUser, error) {
	return s.repo.GetUserByID(ctx, userID)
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

	refreshToken := generateToken()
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

func (s *Service) Refresh(ctx context.Context, refreshToken string) (AuthTokens, error) {
	refreshTokenHashOld := sha256.Sum256([]byte(refreshToken))
	refreshTokenNew := generateToken()
	refreshTokenHashNew := sha256.Sum256([]byte(refreshTokenNew))
	expiresAt := time.Now().Add(7 * 24 * time.Hour)

	userID, err := s.repo.RotateRefreshToken(ctx, refreshTokenHashOld, refreshTokenHashNew, expiresAt)
	if err != nil {
		return AuthTokens{}, fmt.Errorf("rotate refresh token: %w", err)
	}

	accessToken, err := s.generateAccessToken(userID)
	if err != nil {
		return AuthTokens{}, fmt.Errorf("generate access token: %w", err)
	}

	return AuthTokens{AccessToken: accessToken, RefreshToken: refreshTokenNew}, nil
}

func (s *Service) generateAccessToken(userID int64) (string, error) {
	idString := strconv.FormatInt(userID, 10)
	timeNow := jwt.NewNumericDate(time.Now())

	claims := jwt.RegisteredClaims{
		Subject:   idString,
		Issuer:    Issuer,
		Audience:  []string{Audience},
		IssuedAt:  timeNow,
		ExpiresAt: jwt.NewNumericDate(timeNow.Add(15 * time.Minute)),
	}

	return jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(s.privateKey)
}

func (s *Service) ValidateAccessToken(token string) (int64, error) {
	claims := jwt.RegisteredClaims{}

	_, err := jwt.ParseWithClaims(token, &claims, func(t *jwt.Token) (any, error) {
		return &s.privateKey.PublicKey, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithIssuer(Issuer),
		jwt.WithAudience(Audience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
	)

	if err != nil {
		return 0, ErrInvalidToken
	}

	if claims.IssuedAt == nil {
		return 0, ErrInvalidToken
	}

	userID, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil {
		return 0, ErrInvalidToken
	}

	if userID <= 0 {
		return 0, ErrInvalidToken
	}

	return userID, nil
}

func generateToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
