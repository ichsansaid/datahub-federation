.PHONY: build test lint migrate clean

# Build all binaries
build:
	go build -o bin/federation ./cmd/federation
	go build -o bin/governance ./cmd/governance
	go build -o bin/schema-gen ./cmd/schema-gen

# Run all tests
test:
	go test ./... -v -race -count=1

# Run linter
lint:
	golangci-lint run ./...

# Run database migrations
migrate:
	@echo "Running migrations..."
	@for f in internal/shared/migrations/*.sql; do \
		echo "Applying $$f"; \
		psql "$(DATABASE_URL)" -f "$$f"; \
	done

# Clean build artifacts
clean:
	rm -rf bin/

# Run tests with coverage
test-coverage:
	go test ./... -v -race -coverprofile=coverage.out
	go tool cover -html=coverage.out -o coverage.html

# Run property-based tests only
test-property:
	go test ./tests/property/... -v -race -count=1

# Start local development environment
dev-up:
	docker compose up -d

# Stop local development environment
dev-down:
	docker compose down

# Tidy dependencies
tidy:
	go mod tidy
