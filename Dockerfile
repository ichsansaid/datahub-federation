# Multi-stage Dockerfile for all Go services
FROM golang:1.25-alpine AS builder

WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build all binaries
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/governance ./cmd/governance
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/federation ./cmd/federation
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/merchant-service ./examples/merchant-service
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/customer-service ./examples/customer-service

# --- Governance Registry ---
FROM alpine:3.20 AS governance
COPY --from=builder /bin/governance /usr/local/bin/governance
EXPOSE 8080
CMD ["governance"]

# --- Federation Engine ---
FROM alpine:3.20 AS federation
COPY --from=builder /bin/federation /usr/local/bin/federation
EXPOSE 8081
CMD ["federation"]

# --- Merchant Service (Example) ---
FROM alpine:3.20 AS merchant-service
COPY --from=builder /bin/merchant-service /usr/local/bin/merchant-service
EXPOSE 8082
CMD ["merchant-service"]

# --- Customer Service (Example) ---
FROM alpine:3.20 AS customer-service
COPY --from=builder /bin/customer-service /usr/local/bin/customer-service
EXPOSE 8083
CMD ["customer-service"]
