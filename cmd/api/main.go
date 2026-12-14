package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"notifyhub/internal/configs"
	"notifyhub/internal/postgres"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	// load configs
	config, err := configs.LoadConfig()
	if err != nil {
		return fmt.Errorf("Load config: %w", err)
	}

	// db connection
	ctxDb, cancelCtxDb := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelCtxDb()

	pool, err := postgres.ConnectDB(ctxDb, config.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()
	log.Println("Postgres connected")
	// Router
	e := echo.New()

	e.Use(middleware.RequestLogger())
	e.Use(middleware.Recover())

	e.GET("/health", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	// configuration server
	ctxApp, cancelCtxApp := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancelCtxApp()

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
	if err := sc.Start(ctxApp, e); err != nil {
		return fmt.Errorf("failed to start server: %w", err)
	}

	return nil
}
