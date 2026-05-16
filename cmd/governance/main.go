package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/governance/adapter/auth"
	"github.com/datahub-federation/datahub-federation/internal/governance/adapter/cache"
	handler "github.com/datahub-federation/datahub-federation/internal/governance/adapter/http"
	"github.com/datahub-federation/datahub-federation/internal/governance/adapter/postgres"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
	"github.com/datahub-federation/datahub-federation/pkg/datahub"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

func main() {
	// Load configuration from environment variables.
	cfg := loadConfig()

	log.Printf("Starting Governance Registry on port %s", cfg.Port)

	// Connect to PostgreSQL.
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Failed to connect to PostgreSQL: %v", err)
	}
	defer pool.Close()

	// Verify database connection.
	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("Failed to ping PostgreSQL: %v", err)
	}
	log.Println("Connected to PostgreSQL")

	// Initialize Redis cache.
	redisOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		log.Fatalf("Failed to parse Redis URL: %v", err)
	}
	redisClient := redis.NewClient(redisOpts)
	defer redisClient.Close()

	if err := redisClient.Ping(ctx).Err(); err != nil {
		log.Fatalf("Failed to ping Redis: %v", err)
	}
	log.Println("Connected to Redis")

	redisCache := datahub.NewRedisCache(redisClient)
	cacheAdapter := cache.NewAdapter(redisCache, cfg.CacheTTL)

	// Create repositories.
	schemaRepo := postgres.NewSchemaRepo(pool)
	tenantRepo := postgres.NewTenantRepo(pool)
	serviceRepo := postgres.NewServiceRepo(pool)
	userRepo := postgres.NewUserRepo(pool)
	auditRepo := postgres.NewAuditRepo(pool)

	// Create use cases.
	schemaRegistry := usecase.NewSchemaRegistry(schemaRepo)
	serviceDiscovery := usecase.NewServiceDiscoveryManager(serviceRepo)
	tenantPolicy := usecase.NewTenantPolicyManager(tenantRepo, schemaRepo, cacheAdapter)
	viewValidator := usecase.NewViewValidator(tenantRepo)
	docGenerator := usecase.NewDocGenerator(schemaRepo, tenantRepo)

	// Create auth provider (JWT by default).
	jwtSecret := []byte(getEnv("JWT_SECRET", "datahub-federation-secret-change-me"))
	tokenTTL := 24 * time.Hour
	authProvider := auth.NewJWTProvider(userRepo, jwtSecret, tokenTTL)

	// Create HTTP handlers.
	syncHandler := handler.NewSyncHandler(schemaRegistry, serviceDiscovery, viewValidator)
	adminHandler := handler.NewAdminHandler(tenantPolicy, serviceDiscovery, schemaRegistry, docGenerator, serviceRepo, auditRepo)
	authHandler := handler.NewAuthHandler(authProvider)
	userHandler := handler.NewUserHandler(userRepo)
	authMiddleware := handler.NewGovAuthMiddleware(authProvider)
	playgroundHandler := handler.NewPlaygroundHandler(tenantPolicy, serviceRepo, getEnv("FEDERATION_ENGINE_URL", "http://localhost:8081"))

	// Create router and HTTP server.
	router := handler.NewRouter(syncHandler, adminHandler, authHandler, userHandler, authMiddleware, playgroundHandler)
	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in a goroutine.
	go func() {
		log.Printf("Governance Registry listening on :%s", cfg.Port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	// Graceful shutdown on SIGINT/SIGTERM.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down Governance Registry...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Governance Registry stopped")
}

// config holds the application configuration loaded from environment variables.
type config struct {
	DatabaseURL string
	RedisURL    string
	Port        string
	CacheTTL    time.Duration
}

// loadConfig reads configuration from environment variables with sensible defaults.
func loadConfig() config {
	cfg := config{
		DatabaseURL: getEnv("DATABASE_URL", "postgres://datahub:datahub_secret@localhost:5432/datahub_federation?sslmode=disable"),
		RedisURL:    getEnv("REDIS_URL", "redis://localhost:6379/0"),
		Port:        getEnv("PORT", "8080"),
	}

	// Parse CACHE_TTL (in seconds), default 300s (5 minutes).
	ttlStr := getEnv("CACHE_TTL", "300")
	ttlSec, err := strconv.Atoi(ttlStr)
	if err != nil {
		log.Printf("Invalid CACHE_TTL %q, using default 300s", ttlStr)
		ttlSec = 300
	}
	cfg.CacheTTL = time.Duration(ttlSec) * time.Second

	return cfg
}

// getEnv returns the value of an environment variable or a default value if not set.
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}


