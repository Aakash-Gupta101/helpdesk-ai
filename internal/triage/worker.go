package triage

import (
	"context"
	"time"

	"go.uber.org/zap"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
)

// saveTimeout gives the final database writes their own time limit, separate
// from the agent's, which may be nearly used up by then.
const saveTimeout = 10 * time.Second

// Worker triages one ticket and saves the outcome. Its Process method is
// the ProcessFunc the pool calls.
type Worker struct {
	store   *repository.Store
	triager *Triager
	model   string
	timeout time.Duration
	log     *zap.Logger
}

func NewWorker(store *repository.Store, triager *Triager, model string, timeout time.Duration, log *zap.Logger) *Worker {
	return &Worker{store: store, triager: triager, model: model, timeout: timeout, log: log}
}

// Process runs the agent with a time limit, then either saves a draft
// waiting for review, or marks triage failed. Never both, never half.
func (w *Worker) Process(ctx context.Context, ticketID uint) {
	log := w.log.With(zap.Uint("ticket_id", ticketID))
	ctx, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()

	ticket, err := w.store.Tickets.GetByID(ctx, ticketID)
	if err != nil {
		log.Error("triage: load ticket", zap.Error(err))
		w.markFailed(ticketID, log)
		return
	}

	log.Info("triage started")
	start := time.Now()
	result, err := w.triager.Run(ctx, ticket)
	took := time.Since(start).Round(time.Millisecond)
	if err != nil {
		log.Warn("triage failed", zap.Error(err), zap.Int("steps", result.Steps), zap.Duration("took", took))
		w.markFailed(ticketID, log)
		return
	}

	draft := &model.AIDraft{
		TicketID:          ticketID,
		SuggestedCategory: result.Category,
		SuggestedPriority: result.Priority,
		Reply:             result.Reply,
		Summary:           result.Summary,
		Status:            model.DraftPendingReview,
		Model:             w.model,
		Steps:             result.Steps,
	}
	saveCtx, cancelSave := context.WithTimeout(context.Background(), saveTimeout)
	defer cancelSave()
	err = w.store.Tx(saveCtx, func(tx *repository.Store) error {
		if err := tx.Drafts.Create(saveCtx, draft); err != nil {
			return err
		}
		return tx.Tickets.SetTriageStatus(saveCtx, ticketID, model.TriageDone)
	})
	if err != nil {
		log.Error("triage: save draft", zap.Error(err))
		w.markFailed(ticketID, log)
		return
	}
	log.Info("triage done",
		zap.Uint("draft_id", draft.ID),
		zap.String("category", string(result.Category)),
		zap.String("priority", string(result.Priority)),
		zap.Int("steps", result.Steps),
		zap.Duration("took", took),
	)
}

func (w *Worker) markFailed(ticketID uint, log *zap.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), saveTimeout)
	defer cancel()
	if err := w.store.Tickets.SetTriageStatus(ctx, ticketID, model.TriageFailed); err != nil {
		log.Error("triage: mark failed", zap.Error(err))
	}
}
