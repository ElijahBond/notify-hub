ENV_FILE = ./internal/configs/.env

docker-up:
	docker compose --env-file $(ENV_FILE) up -d

docker-down:
	docker compose --env-file $(ENV_FILE) down

run:
	go run cmd/api/main.go
