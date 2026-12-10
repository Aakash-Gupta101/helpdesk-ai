package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

type MessageRepository interface {
	Create(ctx context.Context, msg *model.Message) error
	// ListByTicket returns the conversation oldest first. Internal notes are
	// left out in the SQL itself when includeInternal is false, so they are
	// never even loaded for a customer.
	ListByTicket(ctx context.Context, ticketID uint, includeInternal bool) ([]model.Message, error)
}

type messageRepository struct {
	db *gorm.DB
}

func (r *messageRepository) Create(ctx context.Context, msg *model.Message) error {
	return r.db.WithContext(ctx).Create(msg).Error
}

func (r *messageRepository) ListByTicket(ctx context.Context, ticketID uint, includeInternal bool) ([]model.Message, error) {
	query := r.db.WithContext(ctx).Where("ticket_id = ?", ticketID)
	if !includeInternal {
		query = query.Where("internal = false")
	}
	msgs := []model.Message{}
	err := query.Order("created_at, id").Find(&msgs).Error
	return msgs, err
}
