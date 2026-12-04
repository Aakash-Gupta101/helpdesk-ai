package service

import (
	"time"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

// The ticket status rules live here, in one place (course, ticket status table):
//
//	open             new, nobody has replied          set when created, or by a customer reply
//	in_progress      staff are working on it          staff
//	waiting_customer staff replied, need an answer    a public staff reply or approving a draft
//	resolved         fixed; customer can reopen       staff
//	closed           finished; no more replies        staff, or the customer on their own ticket

// setStatus moves a ticket to a new status and keeps resolved_at in step:
// set when it becomes resolved, kept when it is closed, cleared when it reopens.
func setStatus(t *model.Ticket, to model.Status, now time.Time) {
	if t.Status == to {
		return
	}
	t.Status = to
	switch to {
	case model.StatusResolved:
		t.ResolvedAt = &now
	case model.StatusClosed:
		// keep resolved_at: a resolved ticket that is then closed was still resolved
	default:
		t.ResolvedAt = nil
	}
}

// afterCustomerReply reopens a ticket the customer answers.
func afterCustomerReply(t *model.Ticket, now time.Time) {
	if t.Status == model.StatusWaitingCustomer || t.Status == model.StatusResolved {
		setStatus(t, model.StatusOpen, now)
	}
}

// afterStaffReply runs for a public staff reply (not an internal note).
// It also records the first response time used by the admin stats.
func afterStaffReply(t *model.Ticket, now time.Time) {
	setStatus(t, model.StatusWaitingCustomer, now)
	if t.FirstReplyAt == nil {
		t.FirstReplyAt = &now
	}
}
