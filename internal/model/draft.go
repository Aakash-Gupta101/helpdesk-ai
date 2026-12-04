package model

import "time"

type DraftStatus string

const (
	DraftPendingReview DraftStatus = "pending_review"
	DraftApproved      DraftStatus = "approved"
	DraftRejected      DraftStatus = "rejected"
)

// AIDraft is what the triage agent proposes. Staff review it; nothing in
// it reaches the customer until a staff member approves it.
type AIDraft struct {
	ID                uint        `gorm:"primaryKey" json:"id"`
	TicketID          uint        `json:"ticket_id"`
	SuggestedCategory Category    `json:"suggested_category"`
	SuggestedPriority Priority    `json:"suggested_priority"`
	Reply             string      `json:"reply"`
	Summary           string      `json:"summary"`
	Status            DraftStatus `json:"status"`
	ReviewedBy        *uint       `json:"reviewed_by"`
	RejectReason      string      `json:"reject_reason"`
	Model             string      `json:"model"`
	Steps             int         `json:"steps"` // model calls used
	CreatedAt         time.Time   `json:"created_at"`
	UpdatedAt         time.Time   `json:"updated_at"`
}

func (AIDraft) TableName() string { return "ai_drafts" }
