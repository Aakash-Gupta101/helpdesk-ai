package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

// Enqueuer hands a ticket to the background triage pool. Enqueue must
// never block; it returns false if the ticket could not be queued.
type Enqueuer interface {
	Enqueue(ticketID uint) bool
}

type TicketService struct {
	store *repository.Store
	queue Enqueuer
	now   func() time.Time
}

func NewTicketService(store *repository.Store, queue Enqueuer) *TicketService {
	return &TicketService{store: store, queue: queue, now: time.Now}
}

type CreateTicketInput struct {
	Subject string
	Body    string
}

// Create raises a new ticket for the customer in the token and queues it
// for AI triage. It returns at once: the request never waits for the model.
func (s *TicketService) Create(ctx context.Context, actor model.Actor, in CreateTicketInput) (*model.Ticket, error) {
	subject, body := strings.TrimSpace(in.Subject), strings.TrimSpace(in.Body)
	if subject == "" {
		return nil, &ValidationError{Field: "subject", Message: "is required"}
	}
	if body == "" {
		return nil, &ValidationError{Field: "body", Message: "is required"}
	}
	ticket := &model.Ticket{
		Subject:      subject,
		Body:         body,
		Status:       model.StatusOpen,
		Priority:     model.PriorityMedium,
		Category:     model.CategoryOther,
		CustomerID:   actor.UserID, // from the token, never from the request body
		TriageStatus: model.TriagePending,
	}
	if err := s.store.Tickets.Create(ctx, ticket); err != nil {
		return nil, err
	}
	if !s.queue.Enqueue(ticket.ID) {
		// Queue full: the ticket is still saved. Mark triage failed so
		// staff can see it and re-run triage later.
		ticket.TriageStatus = model.TriageFailed
		if err := s.store.Tickets.SetTriageStatus(ctx, ticket.ID, model.TriageFailed); err != nil {
			return nil, err
		}
	}
	return ticket, nil
}

type ListTicketsInput struct {
	Status       model.Status
	Priority     model.Priority
	Category     model.Category
	AssignedToMe bool
	Page         int
	Limit        int
}

type TicketPage struct {
	Items []model.Ticket `json:"items"`
	Page  int            `json:"page"`
	Limit int            `json:"limit"`
	Total int64          `json:"total"`
}

// List shows customers only their own tickets; staff see the whole queue.
func (s *TicketService) List(ctx context.Context, actor model.Actor, in ListTicketsInput) (*TicketPage, error) {
	filter := repository.TicketFilter{
		Status:   in.Status,
		Priority: in.Priority,
		Category: in.Category,
		Page:     max(in.Page, 1),
		Limit:    in.Limit,
	}
	if filter.Limit < 1 {
		filter.Limit = defaultPageSize
	}
	filter.Limit = min(filter.Limit, maxPageSize)

	if actor.IsStaff() {
		if in.AssignedToMe {
			filter.AssigneeID = &actor.UserID
		}
	} else {
		filter.CustomerID = &actor.UserID
	}

	items, total, err := s.store.Tickets.List(ctx, filter)
	if err != nil {
		return nil, err
	}
	return &TicketPage{Items: items, Page: filter.Page, Limit: filter.Limit, Total: total}, nil
}

type TicketDetail struct {
	Ticket   *model.Ticket
	Messages []model.Message
}

// Get returns a ticket with its conversation. Customers never get internal notes.
func (s *TicketService) Get(ctx context.Context, actor model.Actor, id uint) (*TicketDetail, error) {
	ticket, err := loadForActor(ctx, s.store, actor, id)
	if err != nil {
		return nil, err
	}
	msgs, err := s.store.Messages.ListByTicket(ctx, id, actor.IsStaff())
	if err != nil {
		return nil, err
	}
	return &TicketDetail{Ticket: ticket, Messages: msgs}, nil
}

// AddMessage posts a reply (or, for staff, an internal note) and applies the status rules.
func (s *TicketService) AddMessage(ctx context.Context, actor model.Actor, ticketID uint, body string, internal bool) (*model.Message, error) {
	if internal && !actor.IsStaff() {
		return nil, ErrForbidden
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, &ValidationError{Field: "body", Message: "is required"}
	}
	var msg *model.Message
	err := s.store.Tx(ctx, func(tx *repository.Store) error {
		ticket, err := loadForActor(ctx, tx, actor, ticketID)
		if err != nil {
			return err
		}
		if ticket.Status == model.StatusClosed {
			return ErrTicketClosed
		}

		msg = &model.Message{TicketID: ticket.ID, AuthorID: actor.UserID, Body: body, Internal: internal}
		if err := tx.Messages.Create(ctx, msg); err != nil {
			return err
		}

		now := s.now()
		switch {
		case internal:
			return nil // internal notes never change the status
		case actor.IsStaff():
			afterStaffReply(ticket, now)
		default:
			afterCustomerReply(ticket, now)
		}
		return tx.Tickets.Update(ctx, ticket)
	})
	if err != nil {
		return nil, err
	}
	return msg, nil
}

// UpdateTicketInput holds the fields a PATCH may change. nil means "leave as is".
// AssigneeID 0 means "unassign".
type UpdateTicketInput struct {
	Status     *model.Status
	Priority   *model.Priority
	Category   *model.Category
	AssigneeID *uint
}

// Update is for staff. A customer may only close their own ticket.
func (s *TicketService) Update(ctx context.Context, actor model.Actor, id uint, in UpdateTicketInput) (*model.Ticket, error) {
	if !actor.IsStaff() {
		onlyClosing := in.Status != nil && *in.Status == model.StatusClosed &&
			in.Priority == nil && in.Category == nil && in.AssigneeID == nil
		if !onlyClosing {
			return nil, ErrForbidden
		}
	}

	ticket, err := loadForActor(ctx, s.store, actor, id)
	if err != nil {
		return nil, err
	}
	if in.Status != nil && *in.Status != ticket.Status {
		if ticket.Status == model.StatusClosed {
			return nil, ErrTicketClosed // closed is final
		}
		setStatus(ticket, *in.Status, s.now())
	}
	if in.Priority != nil {
		ticket.Priority = *in.Priority
	}
	if in.Category != nil {
		ticket.Category = *in.Category
	}
	if in.AssigneeID != nil {
		if err := s.setAssignee(ctx, ticket, *in.AssigneeID); err != nil {
			return nil, err
		}
	}
	if err := s.store.Tickets.Update(ctx, ticket); err != nil {
		return nil, err
	}
	return ticket, nil
}

func (s *TicketService) setAssignee(ctx context.Context, ticket *model.Ticket, userID uint) error {
	if userID == 0 {
		ticket.AssigneeID = nil
		return nil
	}
	user, err := s.store.Users.GetByID(ctx, userID)
	if errors.Is(err, model.ErrNotFound) || (err == nil && user.Role == model.RoleCustomer) {
		return &ValidationError{Field: "assignee_id", Message: "must be a staff member or admin"}
	}
	if err != nil {
		return err
	}
	ticket.AssigneeID = &user.ID
	return nil
}

// loadForActor fetches a ticket the actor may see. A customer asking for
// someone else's ticket gets ErrNotFound (404), not ErrForbidden (403),
// so nobody can find out which ticket IDs exist.
func loadForActor(ctx context.Context, store *repository.Store, actor model.Actor, id uint) (*model.Ticket, error) {
	ticket, err := store.Tickets.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !actor.IsStaff() && ticket.CustomerID != actor.UserID {
		return nil, model.ErrNotFound
	}
	return ticket, nil
}
