package service

import (
	"context"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
)

type StatsService struct {
	store *repository.Store
}

func NewStatsService(store *repository.Store) *StatsService {
	return &StatsService{store: store}
}

type Stats struct {
	TicketsByStatus         map[model.Status]int64 `json:"tickets_by_status"`
	AvgFirstResponseSeconds *float64               `json:"avg_first_response_seconds"` // null until any ticket has a reply
	Drafts                  DraftStats             `json:"drafts"`
}

type DraftStats struct {
	PendingReview int64 `json:"pending_review"`
	Approved      int64 `json:"approved"`
	Rejected      int64 `json:"rejected"`
	// ApprovalRate is approved / (approved + rejected); null until any draft is reviewed.
	ApprovalRate *float64 `json:"approval_rate"`
}

func (s *StatsService) Get(ctx context.Context) (*Stats, error) {
	byStatus, err := s.store.Stats.TicketCountsByStatus(ctx)
	if err != nil {
		return nil, err
	}
	// Show every status, even those with no tickets.
	for _, st := range []model.Status{model.StatusOpen, model.StatusInProgress, model.StatusWaitingCustomer, model.StatusResolved, model.StatusClosed} {
		byStatus[st] += 0
	}
	avg, err := s.store.Stats.AvgFirstResponseSeconds(ctx)
	if err != nil {
		return nil, err
	}
	drafts, err := s.store.Stats.DraftCountsByStatus(ctx)
	if err != nil {
		return nil, err
	}

	ds := DraftStats{
		PendingReview: drafts[model.DraftPendingReview],
		Approved:      drafts[model.DraftApproved],
		Rejected:      drafts[model.DraftRejected],
	}
	if reviewed := ds.Approved + ds.Rejected; reviewed > 0 {
		rate := float64(ds.Approved) / float64(reviewed)
		ds.ApprovalRate = &rate
	}
	return &Stats{TicketsByStatus: byStatus, AvgFirstResponseSeconds: avg, Drafts: ds}, nil
}
