package configs

import (
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	HTTPAddr    string
	DatabaseURL string
}

func LoadConfig() (Config, error) {
	if err := godotenv.Load("./internal/configs/.env"); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			log.Printf("Loading .env file not exist: %v", err)
		} else {
			return Config{}, fmt.Errorf("Error  loading .env file: %w", err)
		}
	}

	httpAddr := os.Getenv("HTTP_ADDR")
	if httpAddr == "" {
		httpAddr = ":8080"
	}

	databaseUrl := os.Getenv("DATABASE_URL")
	if databaseUrl == "" {
		return Config{}, errors.New("Error load database URL")
	}

	return Config{HTTPAddr: httpAddr, DatabaseURL: databaseUrl}, nil
}
