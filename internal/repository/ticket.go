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

type TicketRepository interface {
	Create(ctx context.Context, ticket *model.Ticket) error
	GetByID(ctx context.Context, id uint) (*model.Ticket, error)
	Update(ctx context.Context, ticket *model.Ticket) error
	List(ctx context.Context, filter TicketFilter) ([]model.Ticket, int64, error)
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
