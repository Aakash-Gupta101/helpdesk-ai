package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

// TicketFilter narrows a ticket list. Empty fields mean "any".
type TicketFilter struct {
	CustomerID *uint // set for customers, so they only see their own tickets
	AssigneeID *uint
	Status     model.Status
	Priority   model.Priority
	Category   model.Category
	Page       int // starts at 1
	Limit      int
}

// SimilarTicket is a past ticket the triage agent can learn from.
type SimilarTicket struct {
	ID         uint
	Subject    string
	Category   model.Category
	Priority   model.Priority
	StaffReply string // first public staff reply; empty if none
}

// ticketDocument must match the GIN index expression in migration 0003.
const ticketDocument = "to_tsvector('english', t.subject || ' ' || t.body)"

type TicketRepository interface {
	Create(ctx context.Context, ticket *model.Ticket) error
	GetByID(ctx context.Context, id uint) (*model.Ticket, error)
	Update(ctx context.Context, ticket *model.Ticket) error
	List(ctx context.Context, filter TicketFilter) ([]model.Ticket, int64, error)
	// SearchSimilar finds resolved or closed tickets matching query, best match first,
	// leaving out the ticket being triaged.
	SearchSimilar(ctx context.Context, excludeID uint, query string, limit int) ([]SimilarTicket, error)

	SetTriageStatus(ctx context.Context, id uint, status model.TriageStatus) error
	// ClaimTriage sets triage_status to pending unless it already is. It
	// returns false when triage is already pending, so a ticket is never
	// queued twice at the same time.
	ClaimTriage(ctx context.Context, id uint) (bool, error)
	PendingTriageIDs(ctx context.Context) ([]uint, error)
}

type ticketRepository struct {
	db *gorm.DB
}

func (r *ticketRepository) Create(ctx context.Context, ticket *model.Ticket) error {
	return r.db.WithContext(ctx).Create(ticket).Error
}

func (r *ticketRepository) GetByID(ctx context.Context, id uint) (*model.Ticket, error) {
	var ticket model.Ticket
	if err := r.db.WithContext(ctx).First(&ticket, id).Error; err != nil {
		return nil, notFound(err)
	}
	return &ticket, nil
}

func (r *ticketRepository) Update(ctx context.Context, ticket *model.Ticket) error {
	return r.db.WithContext(ctx).Save(ticket).Error
}

// List returns one page of tickets, newest first, plus the total count for the filter.
func (r *ticketRepository) List(ctx context.Context, f TicketFilter) ([]model.Ticket, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.Ticket{})
	if f.CustomerID != nil {
		query = query.Where("customer_id = ?", *f.CustomerID)
	}
	if f.AssigneeID != nil {
		query = query.Where("assignee_id = ?", *f.AssigneeID)
	}
	if f.Status != "" {
		query = query.Where("status = ?", f.Status)
	}
	if f.Priority != "" {
		query = query.Where("priority = ?", f.Priority)
	}
	if f.Category != "" {
		query = query.Where("category = ?", f.Category)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	tickets := []model.Ticket{}
	err := query.Order("created_at DESC, id DESC").
		Offset((f.Page - 1) * f.Limit).
		Limit(f.Limit).
		Find(&tickets).Error
	return tickets, total, err
}

func (r *ticketRepository) SearchSimilar(ctx context.Context, excludeID uint, query string, limit int) ([]SimilarTicket, error) {
	results := []SimilarTicket{}
	err := r.db.WithContext(ctx).Raw(`
		SELECT t.id, t.subject, t.category, t.priority,
		       COALESCE((
		           SELECT m.body
		           FROM messages m
		           JOIN users u ON u.id = m.author_id
		           WHERE m.ticket_id = t.id AND m.internal = false AND u.role IN ('staff', 'admin')
		           ORDER BY m.created_at, m.id
		           LIMIT 1
		       ), '') AS staff_reply
		FROM tickets t
		WHERE t.status IN ('resolved', 'closed')
		  AND t.id <> ?
		  AND `+ticketDocument+` @@ plainto_tsquery('english', ?)
		ORDER BY ts_rank(`+ticketDocument+`, plainto_tsquery('english', ?)) DESC
		LIMIT ?`,
		excludeID, query, query, limit,
	).Scan(&results).Error
	return results, err
}

func (r *ticketRepository) SetTriageStatus(ctx context.Context, id uint, status model.TriageStatus) error {
	return r.db.WithContext(ctx).Model(&model.Ticket{}).Where("id = ?", id).Update("triage_status", status).Error
}

func (r *ticketRepository) ClaimTriage(ctx context.Context, id uint) (bool, error) {
	result := r.db.WithContext(ctx).Model(&model.Ticket{}).
		Where("id = ? AND triage_status <> ?", id, model.TriagePending).
		Update("triage_status", model.TriagePending)
	return result.RowsAffected == 1, result.Error
}

func (r *ticketRepository) PendingTriageIDs(ctx context.Context) ([]uint, error) {
	var ids []uint
	err := r.db.WithContext(ctx).Model(&model.Ticket{}).
		Where("triage_status = ?", model.TriagePending).
		Order("id").
		Pluck("id", &ids).Error
	return ids, err
}
