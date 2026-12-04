package main

import (
	"context"
	"fmt"
	"os"

	"go.uber.org/zap"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/ai"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/config"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/handler"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/service"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/triage"
)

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

	db, err := repository.Connect(cfg.DatabaseURL)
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
		return err
	}
	log.Info("triage pool started",
		zap.Int("workers", cfg.TriageWorkers),
		zap.String("model", cfg.LLMModel),
		zap.Int("resumed", queued),
	)

	tokens := service.NewTokenManager(cfg.JWTSecret)
	users := service.NewUserService(store)
	router := handler.NewRouter(handler.Deps{
		Log:     log,
		Tokens:  tokens,
		Auth:    service.NewAuthService(store, tokens),
		Users:   users,
		Tickets: service.NewTicketService(store, pool),
		KB:      service.NewKBService(store),
		Drafts:  service.NewDraftService(store, pool),
		Stats:   service.NewStatsService(store),
	})

	log.Info("listening", zap.String("port", cfg.Port))
	return router.Run(":" + cfg.Port)
}

func newLogger(appEnv string) (*zap.Logger, error) {
	if appEnv == "development" {
		return zap.NewDevelopment()
	}
	return zap.NewProduction()
}
