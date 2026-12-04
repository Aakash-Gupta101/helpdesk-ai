// Command api is the HelpDesk AI server: config, database, LLM client,
// triage worker pool, HTTP router, and graceful shutdown.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/ai"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/config"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/handler"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/service"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/triage"
)

// shutdownTimeout is how long in-flight HTTP requests get to finish.
const shutdownTimeout = 15 * time.Second

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log, err := newLogger(cfg.AppEnv)
	if err != nil {
		return err
	}
	defer log.Sync()
	if cfg.AppEnv != "development" {
		gin.SetMode(gin.ReleaseMode) // no route listing or debug warnings in production
	}

	db, err := repository.Connect(cfg.DatabaseURL) // also runs migrations
	if err != nil {
		return err
	}
	store := repository.NewStore(db)

	// AI triage: LLM client → triager (agent + tools) → worker (saves drafts) → pool (background).
	llm := ai.NewClient(cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMModel)
	triager := triage.NewTriager(llm, triage.StoreSearcher{Store: store}, log)
	worker := triage.NewWorker(store, triager, cfg.LLMModel, cfg.TriageTimeout, log)
	pool := triage.NewPool(cfg.TriageWorkers, worker.Process, log)
	pool.Start()
	queued, err := pool.Resume(context.Background(), store.Tickets)
	if err != nil {
		pool.Stop()
		return err
	}
	log.Info("triage pool started",
		zap.Int("workers", cfg.TriageWorkers),
		zap.String("model", cfg.LLMModel),
		zap.Duration("timeout", cfg.TriageTimeout),
		zap.Int("resumed", queued),
	)

	tokens := service.NewTokenManager(cfg.JWTSecret)
	router := handler.NewRouter(handler.Deps{
		Log:    log,
		DB:     store,
		Tokens: tokens,

		Auth:    service.NewAuthService(store, tokens),
		Users:   service.NewUserService(store),
		Tickets: service.NewTicketService(store, pool),
		KB:      service.NewKBService(store),
		Drafts:  service.NewDraftService(store, pool),
		Stats:   service.NewStatsService(store),

		CORSOrigins:         cfg.CORSAllowedOrigins,
		RateLimitPerMin:     cfg.RateLimitPerMin,
		AuthRateLimitPerMin: cfg.AuthRateLimitPerMin,
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}
	serveErr := make(chan error, 1)
	go func() {
		log.Info("listening", zap.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	// Wait for Ctrl+C (SIGINT) or docker stop (SIGTERM).
	stop, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	select {
	case err := <-serveErr:
		pool.Stop()
		return err
	case <-stop.Done():
	}

	// Shutdown order (course, lesson 23.8):
	// 1. stop taking HTTP requests and let current ones finish, so no new tickets are queued;
	// 2. stop the pool: workers finish the ticket they are on, the rest stay pending for Resume.
	log.Info("shutting down: stopping HTTP server")
	ctx, cancelShutdown := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancelShutdown()
	if err := srv.Shutdown(ctx); err != nil {
		log.Error("http shutdown", zap.Error(err))
	}
	log.Info("shutting down: waiting for triage workers")
	pool.Stop()
	log.Info("stopped cleanly")
	return nil
}

func newLogger(appEnv string) (*zap.Logger, error) {
	if appEnv == "development" {
		// Readable lines for a terminal; stack traces only for errors.
		return zap.NewDevelopment(zap.AddStacktrace(zap.ErrorLevel))
	}
	return zap.NewProduction() // JSON lines for log tools
}
