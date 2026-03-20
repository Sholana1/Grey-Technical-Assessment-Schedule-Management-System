
.PHONY: build run test proto docker clean

# Variables
APP_NAME = appointment-service
DOCKER_IMAGE = $(APP_NAME):latest
PROTO_DIR = api/proto
GO_OUT = .

build:
	go build -o bin/server cmd/server/main.go

run:
	go run cmd/server/main.go

proto:
	protoc --go_out=$(GO_OUT) --go_opt=paths=source_relative \
		--go-grpc_out=$(GO_OUT) --go-grpc_opt=paths=source_relative \
		$(PROTO_DIR)/appointment.proto

test:
	go test -v ./...

test-race:
	go test -race -v ./...

test-integration:
	docker-compose up -d postgres redis kafka
	go test -v ./... -tags=integration
	docker-compose down

docker-build:
	docker build -t $(DOCKER_IMAGE) .

docker-up:
	docker-compose up -d

docker-down:
	docker-compose down

docker-logs:
	docker-compose logs -f appointment-service

clean:
	rm -rf bin/
	docker-compose down -v

deps:
	go mod download
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

fmt:
	go fmt ./...

lint:
	golangci-lint run



migrate-up:
	migrate -path migrations -database "$(DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/appointments?sslmode=disable)" up

migrate-down:
	migrate -path migrations -database "$(DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/appointments?sslmode=disable)" down

mocks:
	mockgen -source=internal/core/ports/repository.go -destination=internal/core/ports/mocks/repository_mock.go
	mockgen -source=internal/core/ports/service.go -destination=internal/core/ports/mocks/service_mock.go
	mockgen -source=internal/core/ports/cache.go -destination=internal/core/ports/mocks/cache_mock.go
	mockgen -source=internal/core/ports/messaging.go -destination=internal/core/ports/mocks/messaging_mock.go

dev-setup:
	make deps
	make proto
	docker-compose up -d postgres redis kafka jaeger
	@echo "Waiting for infrastructure..."
	@sleep 5
	@echo "Development environment ready!"
	@echo "PostgreSQL: localhost:5432"
	@echo "Redis: localhost:6379"
	@echo "Kafka: localhost:9092"
	@echo "Jaeger UI: http://localhost:16686"

help:
	@echo "Available targets:"
	@echo "  build          - Build the binary"
	@echo "  run            - Run the server locally"
	@echo "  proto          - Generate Go code from protobuf"
	@echo "  test           - Run unit tests"
	@echo "  test-race      - Run tests with race detector"
	@echo "  test-integration - Run integration tests"
	@echo "  docker-build   - Build Docker image"
	@echo "  docker-up      - Start all services with docker-compose"
	@echo "  docker-down    - Stop all services"
	@echo "  docker-logs    - View service logs"
	@echo "  deps           - Install Go dependencies and tools"
	@echo "  fmt            - Format Go code"
	@echo "  lint           - Run linter"
	@echo "  clean          - Clean build artifacts and volumes"
	@echo "  dev-setup      - Setup full development environment"

