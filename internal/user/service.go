package user

import (
	"context"
	"fmt"
	"strings"
)

type userRepository interface {
	CreateUser(ctx context.Context, u *User) error
}

type Service struct {
	repo userRepository
}

func NewService(repo userRepository) *Service {
	return &Service{repo: repo}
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
