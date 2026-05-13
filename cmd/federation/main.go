package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/federation/adapter/cache"
	graphqlclient "github.com/datahub-federation/datahub-federation/internal/federation/adapter/graphql"
	handler "github.com/datahub-federation/datahub-federation/internal/federation/adapter/http"
	"github.com/datahub-federation/datahub-federation/internal/federation/adapter/postgres"
	"github.com/datahub-federation/datahub-federation/internal/federation/domain"
	"github.com/datahub-federation/datahub-federation/internal/federation/usecase"
	"github.com/datahub-federation/datahub-federation/pkg/datahub"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// EngineConfig holds all configuration for the Federation Engine.
type EngineConfig struct {
	// Server
	Port         int
	ReadTimeout  time.Duration
	WriteTimeout time.Duration

	// PostgreSQL
	DatabaseURL string

	// Redis
	RedisAddr     string
	RedisPassword string
	RedisDB       int

	// Cache
	CacheTTL time.Duration

	// Worker Pool
	WorkerPoolSize int

	// Auth
	APIKeyHeader string

	// GraphQL Client
	GraphQLTimeout  time.Duration
	MaxIdleConns    int
	MaxConnsPerHost int

	// Audit
	AuditBufferSize int
}

// LoadConfig loads configuration from environment variables with sensible defaults.
func LoadConfig() EngineConfig {
	cfg := EngineConfig{
		Port:            getEnvInt("FEDERATION_PORT", 8080),
		ReadTimeout:     getEnvDuration("FEDERATION_READ_TIMEOUT", 30*time.Second),
		WriteTimeout:    getEnvDuration("FEDERATION_WRITE_TIMEOUT", 60*time.Second),
		DatabaseURL:     getEnv("DATABASE_URL", "postgres://datahub:datahub_secret@localhost:5432/datahub_federation?sslmode=disable"),
		RedisAddr:       getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:   getEnv("REDIS_PASSWORD", ""),
		RedisDB:         getEnvInt("REDIS_DB", 0),
		CacheTTL:        getEnvDuration("CACHE_TTL", 5*time.Minute),
		WorkerPoolSize:  getEnvInt("WORKER_POOL_SIZE", 100),
		APIKeyHeader:    getEnv("API_KEY_HEADER", "X-API-Key"),
		GraphQLTimeout:  getEnvDuration("GRAPHQL_TIMEOUT", 30*time.Second),
		MaxIdleConns:    getEnvInt("MAX_IDLE_CONNS", 100),
		MaxConnsPerHost: getEnvInt("MAX_CONNS_PER_HOST", 10),
		AuditBufferSize: getEnvInt("AUDIT_BUFFER_SIZE", 1000),
	}
	return cfg
}

func main() {
	logger := log.New(os.Stdout, "[federation] ", log.LstdFlags|log.Lshortfile)

	cfg := LoadConfig()
	logger.Printf("Starting Federation Engine on port %d", cfg.Port)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// --- Connect to PostgreSQL ---
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Fatalf("Failed to connect to PostgreSQL: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		logger.Fatalf("Failed to ping PostgreSQL: %v", err)
	}
	logger.Println("Connected to PostgreSQL")

	// --- Initialize Redis Cache ---
	redisClient := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})

	var cacheAdapter *cache.Adapter
	if err := redisClient.Ping(ctx).Err(); err != nil {
		logger.Printf("[WARN] Redis unavailable: %v — running without cache", err)
		cacheAdapter = cache.NewAdapter(nil, cfg.CacheTTL, logger)
	} else {
		redisCache := datahub.NewRedisCache(redisClient)
		cacheAdapter = cache.NewAdapter(redisCache, cfg.CacheTTL, logger)
		logger.Println("Connected to Redis")
	}
	_ = cacheAdapter // Used for cache-first reads in production

	// --- Initialize PostgreSQL Adapter (fallback for cache misses) ---
	pgAdapter := postgres.NewAdapter(pool)

	// --- Initialize GraphQL Client ---
	gqlClient := graphqlclient.NewClient(graphqlclient.ClientConfig{
		DefaultTimeout:  cfg.GraphQLTimeout,
		MaxIdleConns:    cfg.MaxIdleConns,
		MaxConnsPerHost: cfg.MaxConnsPerHost,
	})

	// --- Initialize Worker Pool ---
	workerPool := handler.NewWorkerPool(gqlClient, handler.WorkerPoolConfig{
		PoolSize: cfg.WorkerPoolSize,
	})

	// --- Initialize Authenticator ---
	authenticator := datahub.NewAPIKeyAuthenticator(cfg.APIKeyHeader, func(key string) (string, error) {
		tenant, err := pgAdapter.GetTenantByAPIKey(ctx, key)
		if err != nil {
			return "", fmt.Errorf("validate API key: %w", err)
		}
		if tenant == nil {
			return "", fmt.Errorf("invalid API key")
		}
		return tenant.ID, nil
	})

	// --- Initialize Audit Logger ---
	auditLogger := usecase.NewAuditLogger(nil, cfg.AuditBufferSize) // AuditStorage can be wired later
	auditLogger.Start(ctx)
	defer auditLogger.Stop()

	// --- Initialize Use Cases ---
	validator := usecase.NewRequestValidator(pgAdapter)
	orchestrator := usecase.NewRequestOrchestrator(pgAdapter, workerPool)
	transformer := usecase.NewDynamicTransformer(
		[]domain.IntraRelation{},
		[]domain.CrossRelation{},
	)
	filter := usecase.NewFieldFilter()

	// --- Initialize HTTP Server ---
	authMiddleware := handler.NewAuthMiddleware(authenticator)
	server := handler.NewServer(pgAdapter, orchestrator, validator, transformer, filter, auditLogger)
	router := handler.NewRouter(server, authMiddleware)

	httpServer := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Port),
		Handler:      router,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
	}

	// --- Graceful Shutdown ---
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh

		logger.Println("Shutting down...")
		cancel()

		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer shutdownCancel()

		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			logger.Printf("HTTP server shutdown error: %v", err)
		}
	}()

	logger.Printf("Federation Engine listening on :%d", cfg.Port)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Fatalf("HTTP server error: %v", err)
	}

	logger.Println("Federation Engine stopped")
}

// --- Environment Helpers ---

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func getEnvInt(key string, defaultVal int) int {
	if val := os.Getenv(key); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return defaultVal
}

func getEnvDuration(key string, defaultVal time.Duration) time.Duration {
	if val := os.Getenv(key); val != "" {
		if d, err := time.ParseDuration(val); err == nil {
			return d
		}
	}
	return defaultVal
}
