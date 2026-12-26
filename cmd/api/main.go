package main

import (
	"context"
	"fmt"
	"log"
	"notifyhub/internal/app"
	"notifyhub/internal/configs"
	"notifyhub/internal/httpserver"
	"notifyhub/internal/postgres"
	"notifyhub/internal/scheduler"
	tgbot "notifyhub/internal/tgBot"
	"os"
	"os/signal"
	"sync"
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

	// services
	srv := app.NewServices(pool, config)
	// bot start
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		err := tgbot.Start(ctxApp, config.BotToken, srv.User, srv.Subscription, srv.Subscriber)
		if err != nil {
			log.Printf("tg bot: %v", err)
		}
	}()
	// scheduler
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := scheduler.Start(ctxApp, srv.Campaign); err != nil {
			log.Printf("scheduler: %v", err)
		}
	}()

	err = httpserver.Start(ctxApp, config, srv)
	cancelCtxApp()
	wg.Wait()
	return err
}
