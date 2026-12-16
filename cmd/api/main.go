package main

import (
	"context"
	"fmt"
	"log"
	"notifyhub/internal/configs"
	"notifyhub/internal/httpserver"
	"notifyhub/internal/postgres"
	"os"
	"os/signal"
	"syscall"
	"time"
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

	// configuration server
	ctxApp, cancelCtxApp := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancelCtxApp()
	return httpserver.Start(ctxApp, config.HTTPAddr, pool)
}
