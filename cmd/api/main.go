package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AnkitSinha0/HashVault/internal/config"
	"github.com/AnkitSinha0/HashVault/internal/database"
	"github.com/AnkitSinha0/HashVault/internal/handlers"
	"github.com/AnkitSinha0/HashVault/internal/queue"
	"github.com/AnkitSinha0/HashVault/internal/repositories"
	"github.com/AnkitSinha0/HashVault/internal/routes"
	"github.com/AnkitSinha0/HashVault/internal/services"
	"github.com/AnkitSinha0/HashVault/internal/storage"
	appjwt "github.com/AnkitSinha0/HashVault/pkg/jwt"
	"github.com/AnkitSinha0/HashVault/pkg/logger"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		panic("failed to load config: " + err.Error())
	}

	logger.Init(cfg.Server.Env)
	defer logger.Sync()
	log := logger.Log

	// --- Infrastructure ---

	db, err := database.NewPostgresDB(cfg, log)
	if err != nil {
		log.Fatal("database connection failed", zap.Error(err))
	}
	if err := database.AutoMigrate(db); err != nil {
		log.Fatal("database migration failed", zap.Error(err))
	}
	log.Info("database migrations complete")

	redisClient, err := database.NewRedisClient(cfg, log)
	if err != nil {
		log.Fatal("redis connection failed", zap.Error(err))
	}

	// The broker reconnects on its own after a connection loss; cancelling
	// workerCtx closes it on shutdown.
	workerCtx, cancelWorker := context.WithCancel(context.Background())
	defer cancelWorker()

	broker, err := queue.Connect(workerCtx, cfg.RabbitMQ.URL, log, queue.NewWorker(log).Handle)
	if err != nil {
		log.Fatal("rabbitmq connection failed", zap.Error(err))
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Fatal("database handle", zap.Error(err))
	}

	// --- Core dependencies ---

	jwtManager := appjwt.NewManager(
		cfg.JWT.AccessSecret,
		time.Duration(cfg.JWT.AccessTTL)*time.Minute,
		time.Duration(cfg.JWT.RefreshTTL)*24*time.Hour,
	)

	s3Client, err := storage.NewS3Client(context.Background(), cfg)
	if err != nil {
		log.Fatal("s3 client init failed", zap.Error(err))
	}

	// --- Repositories ---

	userRepo := repositories.NewUserRepository(db)
	folderRepo := repositories.NewFolderRepository(db)
	fileRepo := repositories.NewFileRepository(db)
	storageObjectRepo := repositories.NewStorageObjectRepository(db)

	// --- Services ---

	authSvc := services.NewAuthService(userRepo, redisClient, jwtManager, broker)
	oauthSvc := services.NewOAuthService(cfg, userRepo, redisClient, jwtManager)
	txManager := repositories.NewTxManager(db)
	fileSvc := services.NewFileService(fileRepo, storageObjectRepo, folderRepo, userRepo, s3Client, txManager, []byte(cfg.S3.KeySecret))
	folderSvc := services.NewFolderService(folderRepo, fileRepo, fileSvc, txManager)

	// --- HTTP server ---

	if cfg.Server.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	r, err := routes.NewEngine(cfg.Server.TrustedProxies, log)
	if err != nil {
		log.Fatal("building router", zap.Error(err))
	}

	routes.Setup(r, routes.Handlers{
		Health: handlers.NewHealthHandler(
			handlers.Check{Name: "postgres", Fn: sqlDB.PingContext},
			handlers.Check{Name: "redis", Fn: func(ctx context.Context) error { return redisClient.Ping(ctx).Err() }},
			handlers.Check{Name: "rabbitmq", Fn: broker.Ready},
		),
		Auth:    handlers.NewAuthHandler(authSvc),
		OAuth:   handlers.NewOAuthHandler(oauthSvc, cfg.Server.Env != "development"),
		Folders: handlers.NewFolderHandler(folderSvc),
		Files:   handlers.NewFileHandler(fileSvc),
	}, jwtManager)

	srv := &http.Server{
		Addr:         ":" + cfg.Server.Port,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Info("server starting", zap.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal("server error", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info("shutting down — draining requests (30s timeout)")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatal("forced shutdown", zap.Error(err))
	}
	// The broker closes after the last request, so a signup that was in
	// flight can still publish its welcome email.
	cancelWorker()
	broker.Wait()
	log.Info("server stopped cleanly")
}
