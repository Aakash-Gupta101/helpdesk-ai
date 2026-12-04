package service

import (
	"context"
	"strings"
	"time"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
)

// DraftService is the human review step: staff read the AI draft, then
// approve it (possibly edited), reject it, or re-run triage.
// All its routes are staff-only.
type DraftService struct {
	store *repository.Store
	queue Enqueuer
	now   func() time.Time
}

func NewDraftService(store *repository.Store, queue Enqueuer) *DraftService {
	return &DraftService{store: store, queue: queue, now: time.Now}
}

// Latest returns the newest draft for a ticket.
func (s *DraftService) Latest(ctx context.Context, ticketID uint) (*model.AIDraft, error) {
	if _, err := s.store.Tickets.GetByID(ctx, ticketID); err != nil {
		return nil, err
	}
	return s.store.Drafts.Latest(ctx, ticketID)
}

type ApproveResult struct {
	Draft   *model.AIDraft `json:"draft"`
	Ticket  *model.Ticket  `json:"ticket"`
	Message *model.Message `json:"message"`
}

// Approve does four things in one transaction, so either all happen or none:
//
//  1. mark the draft approved
//  2. post the reply (edited if given) as a message from this staff member
//  3. apply the suggested category and priority to the ticket
//  4. set the ticket to waiting_customer, and first_reply_at if empty
func (s *DraftService) Approve(ctx context.Context, actor model.Actor, ticketID uint, editedReply string) (*ApproveResult, error) {
	var result ApproveResult
	err := s.store.Tx(ctx, func(tx *repository.Store) error {
		draft, err := latestPending(ctx, tx, ticketID)
		if err != nil {
			return err
		}
		ticket, err := tx.Tickets.GetByID(ctx, ticketID)
		if err != nil {
			return err
		}
		if ticket.Status == model.StatusClosed {
			return ErrTicketClosed
		}

		// 1. Only succeeds if the draft is still pending: stops a double approval.
		ok, err := tx.Drafts.Decide(ctx, draft.ID, model.DraftApproved, actor.UserID, "")
		if err != nil {
			return err
		}
		if !ok {
			return ErrDraftNotPending
		}
		draft.Status, draft.ReviewedBy = model.DraftApproved, &actor.UserID

		// 2. The reply goes out as the staff member, not as "the AI".
		reply := strings.TrimSpace(editedReply)
		if reply == "" {
			reply = draft.Reply
		}
		msg := &model.Message{TicketID: ticketID, AuthorID: actor.UserID, Body: reply}
		if err := tx.Messages.Create(ctx, msg); err != nil {
			return err
		}

		// 3 and 4.
		ticket.Category = draft.SuggestedCategory
		ticket.Priority = draft.SuggestedPriority
		afterStaffReply(ticket, s.now())
		if err := tx.Tickets.Update(ctx, ticket); err != nil {
			return err
		}

		result = ApproveResult{Draft: draft, Ticket: ticket, Message: msg}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// Reject marks the latest draft rejected. Nothing is sent to the customer.
func (s *DraftService) Reject(ctx context.Context, actor model.Actor, ticketID uint, reason string) (*model.AIDraft, error) {
	draft, err := latestPending(ctx, s.store, ticketID)
	if err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(reason)
	ok, err := s.store.Drafts.Decide(ctx, draft.ID, model.DraftRejected, actor.UserID, reason)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrDraftNotPending
	}
	draft.Status, draft.ReviewedBy, draft.RejectReason = model.DraftRejected, &actor.UserID, reason
	return draft, nil
}

// Retriage queues the ticket for a fresh AI run. The new draft becomes the latest.
func (s *DraftService) Retriage(ctx context.Context, ticketID uint) error {
	if _, err := s.store.Tickets.GetByID(ctx, ticketID); err != nil {
		return err
	}
	claimed, err := s.store.Tickets.ClaimTriage(ctx, ticketID)
	if err != nil {
		return err
	}
	if !claimed {
		return ErrTriageRunning
	}
	if !s.queue.Enqueue(ticketID) {
		if err := s.store.Tickets.SetTriageStatus(ctx, ticketID, model.TriageFailed); err != nil {
			return err
		}
		return ErrQueueFull
	}
	return nil
}

// latestPending returns the newest draft if it is still waiting for review.
// Only the newest draft can be approved or rejected.
func latestPending(ctx context.Context, store *repository.Store, ticketID uint) (*model.AIDraft, error) {
	draft, err := store.Drafts.Latest(ctx, ticketID)
	if err != nil {
		return nil, err
	}
	if draft.Status != model.DraftPendingReview {
		return nil, ErrDraftNotPending
	}
	return draft, nil
}
