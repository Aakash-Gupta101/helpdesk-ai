package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

type StatsRepository interface {
	TicketCountsByStatus(ctx context.Context) (map[model.Status]int64, error)
	// AvgFirstResponseSeconds is nil when no ticket has a reply yet.
	AvgFirstResponseSeconds(ctx context.Context) (*float64, error)
	DraftCountsByStatus(ctx context.Context) (map[model.DraftStatus]int64, error)
}

type statsRepository struct {
	db *gorm.DB
}

type countRow struct {
	Status string
	Count  int64
}

func (r *statsRepository) TicketCountsByStatus(ctx context.Context) (map[model.Status]int64, error) {
	var rows []countRow
	err := r.db.WithContext(ctx).Raw(`SELECT status, count(*) AS count FROM tickets GROUP BY status`).Scan(&rows).Error
	counts := map[model.Status]int64{}
	for _, row := range rows {
		counts[model.Status(row.Status)] = row.Count
	}
	return counts, err
}

func (r *statsRepository) AvgFirstResponseSeconds(ctx context.Context) (*float64, error) {
	var avg *float64
	err := r.db.WithContext(ctx).Raw(`
		SELECT AVG(EXTRACT(EPOCH FROM first_reply_at - created_at))::float8
		FROM tickets
		WHERE first_reply_at IS NOT NULL`).Scan(&avg).Error
	return avg, err
}

func (r *statsRepository) DraftCountsByStatus(ctx context.Context) (map[model.DraftStatus]int64, error) {
	var rows []countRow
	err := r.db.WithContext(ctx).Raw(`SELECT status, count(*) AS count FROM ai_drafts GROUP BY status`).Scan(&rows).Error
	counts := map[model.DraftStatus]int64{}
	for _, row := range rows {
		counts[model.DraftStatus(row.Status)] = row.Count
	}
	return counts, err
}
