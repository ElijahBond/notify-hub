package app

import (
	"notifyhub/internal/audiences"
	"notifyhub/internal/campaign"
	"notifyhub/internal/configs"
	"notifyhub/internal/subscriber"
	"notifyhub/internal/subscription"
	"notifyhub/internal/user"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Services struct {
	User         *user.Service
	Audience     *audiences.Service
	Subscription *subscription.Service
	Subscriber   *subscriber.Service
	Campaign     *campaign.Service
}

func NewServices(pool *pgxpool.Pool, config configs.Config) *Services {
	// user
	userRepo := user.NewRepository(pool)
	userService := user.NewService(userRepo, config.PrivateKey, config.BotUsername)

	//audience
	audiencesRepo := audiences.NewRepository(pool)
	audiencesService := audiences.NewService(audiencesRepo, config.BotUsername)

	//subscription
	subscriptionRepo := subscription.NewRepository(pool)
	subscriptionService := subscription.NewService(subscriptionRepo)

	// subscriber
	subscriberRepo := subscriber.NewRepository(pool)
	subscriberService := subscriber.NewService(subscriberRepo)

	// campaign
	campRepo := campaign.NewRepository(pool)
	campService := campaign.NewService(campRepo)

	return &Services{
		User:         userService,
		Audience:     audiencesService,
		Subscription: subscriptionService,
		Subscriber:   subscriberService,
		Campaign:     campService,
	}
}
