package service

import (
	"testing"
	"time"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

func TestStatusRules(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	earlier := now.Add(-time.Hour)

	tests := []struct {
		name         string
		from         model.Status
		resolvedAt   *time.Time
		apply        func(*model.Ticket)
		want         model.Status
		wantResolved bool
	}{
		{"customer reply on waiting_customer reopens", model.StatusWaitingCustomer, nil,
			func(t *model.Ticket) { afterCustomerReply(t, now) }, model.StatusOpen, false},
		{"customer reply on resolved reopens and clears resolved_at", model.StatusResolved, &earlier,
			func(t *model.Ticket) { afterCustomerReply(t, now) }, model.StatusOpen, false},
		{"customer reply on in_progress keeps it", model.StatusInProgress, nil,
			func(t *model.Ticket) { afterCustomerReply(t, now) }, model.StatusInProgress, false},
		{"customer reply on open keeps it", model.StatusOpen, nil,
			func(t *model.Ticket) { afterCustomerReply(t, now) }, model.StatusOpen, false},
		{"staff reply moves to waiting_customer", model.StatusOpen, nil,
			func(t *model.Ticket) { afterStaffReply(t, now) }, model.StatusWaitingCustomer, false},
		{"resolving sets resolved_at", model.StatusInProgress, nil,
			func(t *model.Ticket) { setStatus(t, model.StatusResolved, now) }, model.StatusResolved, true},
		{"closing a resolved ticket keeps resolved_at", model.StatusResolved, &earlier,
			func(t *model.Ticket) { setStatus(t, model.StatusClosed, now) }, model.StatusClosed, true},
		{"reopening by staff clears resolved_at", model.StatusResolved, &earlier,
			func(t *model.Ticket) { setStatus(t, model.StatusInProgress, now) }, model.StatusInProgress, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ticket := &model.Ticket{Status: tt.from, ResolvedAt: tt.resolvedAt}
			tt.apply(ticket)
			if ticket.Status != tt.want {
				t.Errorf("status = %q, want %q", ticket.Status, tt.want)
			}
			if (ticket.ResolvedAt != nil) != tt.wantResolved {
				t.Errorf("resolved_at = %v, want set=%v", ticket.ResolvedAt, tt.wantResolved)
			}
		})
	}
}

func TestStaffReplySetsFirstReplyOnce(t *testing.T) {
	first := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	ticket := &model.Ticket{Status: model.StatusOpen}

	afterStaffReply(ticket, first)
	afterStaffReply(ticket, first.Add(time.Hour))

	if ticket.FirstReplyAt == nil || !ticket.FirstReplyAt.Equal(first) {
		t.Errorf("first_reply_at = %v, want %v", ticket.FirstReplyAt, first)
	}
}
