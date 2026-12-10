// Command triage runs the AI agent on one ticket against the real model
// and prints the result. It is a dry run: nothing is saved.
//
//	go run ./cmd/triage -id=5
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/ai"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/config"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/triage"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "triage failed:", err)
		os.Exit(1)
	}
}

func run() error {
	id := flag.Uint("id", 0, "ticket ID to triage")
	flag.Parse()
	if *id == 0 {
		return errors.New("usage: triage -id=<ticket id>")
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log, err := zap.NewDevelopment(zap.AddStacktrace(zap.ErrorLevel))
	if err != nil {
		return err
	}
	defer log.Sync()

	db, err := repository.Connect(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	store := repository.NewStore(db)
	ticket, err := store.Tickets.GetByID(context.Background(), *id)
	if err != nil {
		return fmt.Errorf("load ticket %d: %w", *id, err)
	}

	llm := ai.NewClient(cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMModel)
	triager := triage.NewTriager(llm, triage.StoreSearcher{Store: store}, log)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.TriageTimeout) // same limit as the worker
	defer cancel()
	start := time.Now()
	result, err := triager.Run(ctx, ticket)
	fmt.Printf("model %s, %d model calls, %s\n", cfg.LLMModel, result.Steps, time.Since(start).Round(time.Millisecond))
	if err != nil {
		return err
	}

	out, _ := json.MarshalIndent(map[string]any{
		"ticket_id": ticket.ID,
		"subject":   ticket.Subject,
		"category":  result.Category,
		"priority":  result.Priority,
		"reply":     result.Reply,
		"summary":   result.Summary,
	}, "", "  ")
	fmt.Println(string(out))
	return nil
}
