package main

import (
	"fmt"
	"os"

	"go.uber.org/zap"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/config"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/handler"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/service"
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

	tokens := service.NewTokenManager(cfg.JWTSecret)
	users := service.NewUserService(store)
	router := handler.NewRouter(handler.Deps{
		Log:     log,
		Tokens:  tokens,
		Auth:    service.NewAuthService(store, tokens),
		Users:   users,
		Tickets: service.NewTicketService(store),
		KB:      service.NewKBService(store),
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
