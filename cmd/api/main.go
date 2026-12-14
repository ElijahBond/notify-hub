package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/joho/godotenv"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	//ENV
	if err := godotenv.Load("./internal/configs/.env"); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			log.Printf("Loading .env file not exist: %v", err)
		} else {
			return fmt.Errorf("Error  loading .env file: %w", err)
		}
	}

	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	e := echo.New()

	e.Use(middleware.RequestLogger())
	e.Use(middleware.Recover())

	e.GET("/health", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	sc := echo.StartConfig{
		Address: addr,
		BeforeServeFunc: func(s *http.Server) error {
			s.ReadHeaderTimeout = 5 * time.Second
			s.ReadTimeout = 10 * time.Second
			s.WriteTimeout = 15 * time.Second
			s.IdleTimeout = 60 * time.Second
			return nil
		}}
	if err := sc.Start(context.Background(), e); err != nil {
		return fmt.Errorf("failed to start server: %w", err)
	}

	return nil
}
