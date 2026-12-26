package httpserver

import (
	"net/http"
	"notifyhub/internal/app"
	"notifyhub/internal/audiences"
	"notifyhub/internal/campaign"
	"notifyhub/internal/configs"
	"notifyhub/internal/middleware"
	"notifyhub/internal/user"

	"github.com/labstack/echo/v5"
)

func RegisterRoutes(e *echo.Echo, config configs.Config, services *app.Services) {
	userHandler := user.NewHandler(services.User, config.CookieSecure)
	audiencesHandler := audiences.NewHandler(services.Audience)
	campaignHandler := campaign.NewHandler(services.Campaign)

	e.GET("/health", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	// session
	e.POST("/register", userHandler.RegisterUser)
	e.POST("/login", userHandler.LoginUser)

	e.POST("/session/refresh", userHandler.RefreshToken)
	e.POST("/session/logout", userHandler.Logout)

	e.GET("/me", userHandler.Me, middleware.Auth(services.User))

	// audience
	e.POST("/audiences", audiencesHandler.CreateAudience, middleware.Auth(services.User))
	e.GET("/audiences", audiencesHandler.GetAudiences, middleware.Auth(services.User))
	e.GET("/audiences/:id", audiencesHandler.GetAudience, middleware.Auth(services.User))
	e.PATCH("/audiences/:id", audiencesHandler.RenameAudience, middleware.Auth(services.User))

	// tg bot
	e.POST("/me/telegram/link", userHandler.GetLink, middleware.Auth(services.User))

	// subscribers
	e.GET("/audiences/:id/subscribers", audiencesHandler.GetSubscribers, middleware.Auth(services.User))

	// campaign
	e.POST("/campaigns", campaignHandler.CreateCampaign, middleware.Auth(services.User))
	e.GET("/campaigns", campaignHandler.GetCampaigns, middleware.Auth(services.User))
	e.GET("/campaigns/:id", campaignHandler.GetCampaign, middleware.Auth(services.User))
	e.PATCH("/campaigns/:id", campaignHandler.UpdateCampaign, middleware.Auth(services.User))

	e.POST("/campaigns/:id/schedule", campaignHandler.ScheduleCampaign, middleware.Auth(services.User))
	e.POST("/campaigns/:id/reschedule", campaignHandler.RescheduleCampaign, middleware.Auth(services.User))
	e.POST("/campaigns/:id/unschedule", campaignHandler.UnscheduleCampaign, middleware.Auth(services.User))
	e.POST("/campaigns/:id/cancel", campaignHandler.CancelCampaign, middleware.Auth(services.User))
	e.POST("/campaigns/:id/start", campaignHandler.StartCampaign, middleware.Auth(services.User))
}
