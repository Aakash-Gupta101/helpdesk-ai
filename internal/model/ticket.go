package model

import "time"

type Status string

const (
	StatusOpen            Status = "open"
	StatusInProgress      Status = "in_progress"
	StatusWaitingCustomer Status = "waiting_customer"
	StatusResolved        Status = "resolved"
	StatusClosed          Status = "closed"
)

type Priority string

const (
	PriorityLow    Priority = "low"
	PriorityMedium Priority = "medium"
	PriorityHigh   Priority = "high"
	PriorityUrgent Priority = "urgent"
)

// Priorities lists the allowed values (course, lesson 23.7).
// A function, not a package variable, so no code can change the list.
func Priorities() []Priority {
	return []Priority{PriorityLow, PriorityMedium, PriorityHigh, PriorityUrgent}
}

type Category string

const (
	CategoryBilling   Category = "billing"
	CategoryTechnical Category = "technical"
	CategoryAccount   Category = "account"
	CategoryOther     Category = "other"
)

// Categories lists the allowed values (course, lesson 23.7).
func Categories() []Category {
	return []Category{CategoryBilling, CategoryTechnical, CategoryAccount, CategoryOther}
}

type TriageStatus string

const (
	TriagePending TriageStatus = "pending"
	TriageDone    TriageStatus = "done"
	TriageFailed  TriageStatus = "failed"
)

type Ticket struct {
	ID           uint         `gorm:"primaryKey" json:"id"`
	Subject      string       `json:"subject"`
	Body         string       `json:"body"`
	Status       Status       `json:"status"`
	Priority     Priority     `json:"priority"`
	Category     Category     `json:"category"`
	CustomerID   uint         `json:"customer_id"`
	AssigneeID   *uint        `json:"assignee_id"` // nil = unassigned
	TriageStatus TriageStatus `json:"triage_status"`
	FirstReplyAt *time.Time   `json:"first_reply_at"`
	ResolvedAt   *time.Time   `json:"resolved_at"`
	CreatedAt    time.Time    `json:"created_at"`
	UpdatedAt    time.Time    `json:"updated_at"`
}

type Message struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	TicketID  uint      `json:"ticket_id"`
	AuthorID  uint      `json:"author_id"`
	Body      string    `json:"body"`
	Internal  bool      `json:"internal"` // staff-only note
	CreatedAt time.Time `json:"created_at"`
}
