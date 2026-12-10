package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

type DraftRepository interface {
	Create(ctx context.Context, draft *model.AIDraft) error
	Latest(ctx context.Context, ticketID uint) (*model.AIDraft, error)
	// Decide moves a draft out of pending_review. It returns false if the
	// draft was no longer pending, so two staff members cannot both approve it.
	Decide(ctx context.Context, id uint, to model.DraftStatus, reviewer uint, reason string) (bool, error)
}

type draftRepository struct {
	db *gorm.DB
}

func (r *draftRepository) Create(ctx context.Context, draft *model.AIDraft) error {
	return r.db.WithContext(ctx).Create(draft).Error
}

func (r *draftRepository) Latest(ctx context.Context, ticketID uint) (*model.AIDraft, error) {
	var draft model.AIDraft
	err := r.db.WithContext(ctx).Where("ticket_id = ?", ticketID).Order("id DESC").First(&draft).Error
	if err != nil {
		return nil, notFound(err)
	}
	return &draft, nil
}

func (r *draftRepository) Decide(ctx context.Context, id uint, to model.DraftStatus, reviewer uint, reason string) (bool, error) {
	// The WHERE status check and the UPDATE happen in one statement,
	// so this cannot race with another reviewer.
	result := r.db.WithContext(ctx).Model(&model.AIDraft{}).
		Where("id = ? AND status = ?", id, model.DraftPendingReview).
		Updates(map[string]any{
			"status":        to,
			"reviewed_by":   reviewer,
			"reject_reason": reason,
			"updated_at":    time.Now(),
		})
	return result.RowsAffected == 1, result.Error
}
