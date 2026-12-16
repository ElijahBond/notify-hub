ENV_FILE = ./internal/configs/.env
include $(ENV_FILE)

docker-up:
	docker compose --env-file $(ENV_FILE) up -d

docker-down:
	docker compose --env-file $(ENV_FILE) down

run:
	go run cmd/api/main.go

migrate-up:
	~/go/bin/goose -env $(ENV_FILE) up
migrate-down:
	~/go/bin/goose -env $(ENV_FILE) down
migrate-status:
	~/go/bin/goose -env $(ENV_FILE) status

# test database
migrate-test-up:
	@GOOSE_DBSTRING=$(TEST_DATABASE_URL) ~/go/bin/goose -env $(ENV_FILE) up