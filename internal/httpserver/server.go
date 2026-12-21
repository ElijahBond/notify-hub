package httpserver

import (
	"context"
	"fmt"
	"net/http"
	"notifyhub/internal/app"
	"notifyhub/internal/configs"
	mw "notifyhub/internal/middleware"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

func Start(
	ctx context.Context,
	config configs.Config,
	services *app.Services,
) error {
	e := echo.New()

	e.Use(middleware.RequestLogger())
	e.Use(middleware.Recover())
	e.Use(mw.MiddlewareCSRF(config.AllowedOrigins))

	RegisterRoutes(e, config, services)

	sc := echo.StartConfig{
		Address: config.HTTPAddr,
		BeforeServeFunc: func(s *http.Server) error {
			s.ReadHeaderTimeout = 5 * time.Second
			s.ReadTimeout = 10 * time.Second
			s.WriteTimeout = 15 * time.Second
			s.IdleTimeout = 60 * time.Second
			return nil
		},
		GracefulTimeout: 10 * time.Second,
	}
	if err := sc.Start(ctx, e); err != nil {
		return fmt.Errorf("failed to start server: %w", err)
	}

	return nil
}
