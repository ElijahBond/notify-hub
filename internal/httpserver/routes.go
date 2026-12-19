package httpserver

import (
	"net/http"
	"notifyhub/internal/audiences"
	"notifyhub/internal/configs"
	"notifyhub/internal/middleware"
	"notifyhub/internal/user"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
)

func RegisterRoutes(e *echo.Echo, pool *pgxpool.Pool, config configs.Config) {
	// user
	userRepo := user.NewRepository(pool)
	userService := user.NewService(userRepo, config.PrivateKey)
	userHandler := user.NewHandler(userService, config.CookieSecure)

	//audience
	audiencesRepo := audiences.NewRepository(pool)
	audiencesService := audiences.NewService(audiencesRepo)
	audiencesHandler := audiences.NewHandler(audiencesService)

	e.GET("/health", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	// session
	e.POST("/register", userHandler.RegisterUser)
	e.POST("/login", userHandler.LoginUser)

	e.POST("/session/refresh", userHandler.RefreshToken)
	e.POST("/session/logout", userHandler.Logout)

	e.GET("/me", userHandler.Me, middleware.Auth(userService))

	// audience
	e.POST("/audiences", audiencesHandler.CreateAudience, middleware.Auth(userService))
	e.GET("/audiences", audiencesHandler.GetAudiences, middleware.Auth(userService))
	e.GET("/audiences/:id", audiencesHandler.GetAudience, middleware.Auth(userService))
	e.PATCH("/audiences/:id", audiencesHandler.RenameAudience, middleware.Auth(userService))
}
