package httpserver

import (
	"net/http"
	"notifyhub/internal/configs"
	"notifyhub/internal/middleware"
	"notifyhub/internal/user"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
)

func RegisterRoutes(e *echo.Echo, pool *pgxpool.Pool, config configs.Config) {
	userRepo := user.NewRepository(pool)
	userService := user.NewService(userRepo, config.PrivateKey)
	userHandler := user.NewHandler(userService, config.CookieSecure)

	e.GET("/health", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})
	e.POST("/register", userHandler.RegisterUser)
	e.POST("/login", userHandler.LoginUser)

	e.POST("/session/refresh", userHandler.RefreshToken)
	e.POST("/session/logout", userHandler.Logout)

	e.GET("/me", userHandler.Me, middleware.Auth(userService))

}
