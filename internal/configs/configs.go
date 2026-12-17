package configs

import (
	"crypto/rsa"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/golang-jwt/jwt/v5"
	"github.com/joho/godotenv"
)

type Config struct {
	HTTPAddr     string
	DatabaseURL  string
	PrivateKey   *rsa.PrivateKey
	CookieSecure bool
}

func LoadConfig() (Config, error) {
	if err := godotenv.Load("./internal/configs/.env"); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			log.Printf("Loading .env file not exist: %v", err)
		} else {
			return Config{}, fmt.Errorf("Error  loading .env file: %w", err)
		}
	}

	// http
	httpAddr := os.Getenv("HTTP_ADDR")
	if httpAddr == "" {
		httpAddr = ":8080"
	}

	// db url
	databaseUrl := os.Getenv("DATABASE_URL")
	if databaseUrl == "" {
		return Config{}, errors.New("Error load database URL")
	}

	// JWT private key
	privateKeyPath := os.Getenv("JWT_PRIVATE_KEY_PATH")
	if privateKeyPath == "" {
		return Config{}, errors.New("Error load private key JWT")
	}

	pemKeyBytes, err := os.ReadFile(privateKeyPath)
	if err != nil {
		return Config{}, fmt.Errorf("Error load private key JWT: %w", err)
	}

	privateKeyPtr, err := jwt.ParseRSAPrivateKeyFromPEM(pemKeyBytes)
	if err != nil {
		return Config{}, fmt.Errorf("parse private key error: %w", err)
	}

	if privateKeyPtr.N.BitLen() < 2048 {
		return Config{}, errors.New("incorect bit length private key")
	}

	// cookie setup
	cookieSecure, ok := os.LookupEnv("COOKIE_SECURE")
	if !ok {
		cookieSecure = "true"
	}

	cs, err := strconv.ParseBool(cookieSecure)
	if err != nil {
		return Config{}, fmt.Errorf("error parse cookie secure: %w", err)
	}

	return Config{
		HTTPAddr:     httpAddr,
		DatabaseURL:  databaseUrl,
		PrivateKey:   privateKeyPtr,
		CookieSecure: cs,
	}, nil
}
