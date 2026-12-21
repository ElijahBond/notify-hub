package app

import (
	"notifyhub/internal/audiences"
	"notifyhub/internal/configs"
	"notifyhub/internal/user"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Services struct {
	User     *user.Service
	Audience *audiences.Service
}

func NewServices(pool *pgxpool.Pool, config configs.Config) *Services {
	// user
	userRepo := user.NewRepository(pool)
	userService := user.NewService(userRepo, config.PrivateKey, config.BotUsername)

	//audience
	audiencesRepo := audiences.NewRepository(pool)
	audiencesService := audiences.NewService(audiencesRepo)

	return &Services{
		User:     userService,
		Audience: audiencesService,
	}
}
