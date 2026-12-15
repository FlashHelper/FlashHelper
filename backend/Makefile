.PHONY: wire docs build migrate migrate-status catalog up down run test fmt clean update

wire:
	@echo "==> Generating Wire..."
	@go tool wire ./cmd/server

docs:
	@echo "==> Synchronizing Swagger with the target OpenAPI contract..."
	@go run ./cmd/specgen

build:
	@echo "==> Building application..."
	@go build -o ./bin/server.exe ./cmd/server
	@go build -o ./bin/migrate.exe ./cmd/migrate
	@go build -o ./bin/catalog.exe ./cmd/catalog
	@go build -o ./bin/moderate.exe ./cmd/moderate
	@go build -o ./bin/maintain.exe ./cmd/maintain

catalog:
	@go run ./cmd/catalog -file data/locations.json

migrate:
	@go run ./cmd/migrate up

migrate-status:
	@go run ./cmd/migrate status

up:
	@echo "==> Building and starting API, PostgreSQL..."
	@docker compose up -d --build

down:
	@echo "==> Stopping services and preserving database volumes..."
	@docker compose down

run:
	@echo "==> Starting server locally..."
	@go run ./cmd/server

test:
	@echo "==> Running tests..."
	@go test ./...

fmt:
	@echo "==> Formatting Go code..."
	@gofmt -w ./cmd ./internal

clean:
	@echo "==> Cleaning build artifacts..."
	@if exist bin rmdir /s /q bin

update: docs wire
	@echo "==> Update completed successfully."
