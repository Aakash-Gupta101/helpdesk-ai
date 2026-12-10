package handler

import (
	"time"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/service"
)

// Customers get their own response shapes. These structs simply have no
// field for internal notes, triage status or assignee, so that data cannot
// leak by accident, even if a later change loads it.

type customerTicket struct {
	ID        uint              `json:"id"`
	Subject   string            `json:"subject"`
	Body      string            `json:"body"`
	Status    model.Status      `json:"status"`
	Priority  model.Priority    `json:"priority"`
	Category  model.Category    `json:"category"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
	Messages  []customerMessage `json:"messages,omitempty"`
}

type customerMessage struct {
	ID        uint      `json:"id"`
	AuthorID  uint      `json:"author_id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

// staffTicket is the full ticket plus every message, internal notes included.
type staffTicket struct {
	*model.Ticket
	Messages []model.Message `json:"messages"`
}

type customerTicketPage struct {
	Items []customerTicket `json:"items"`
	Page  int              `json:"page"`
	Limit int              `json:"limit"`
	Total int64            `json:"total"`
}

func toCustomerTicket(t *model.Ticket) customerTicket {
	return customerTicket{
		ID: t.ID, Subject: t.Subject, Body: t.Body,
		Status: t.Status, Priority: t.Priority, Category: t.Category,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

func toCustomerMessage(m model.Message) customerMessage {
	return customerMessage{ID: m.ID, AuthorID: m.AuthorID, Body: m.Body, CreatedAt: m.CreatedAt}
}

func toCustomerDetail(d *service.TicketDetail) customerTicket {
	view := toCustomerTicket(d.Ticket)
	view.Messages = make([]customerMessage, 0, len(d.Messages))
	for _, m := range d.Messages {
		if m.Internal {
			continue // already filtered in SQL; checked again here to be safe
		}
		view.Messages = append(view.Messages, toCustomerMessage(m))
	}
	return view
}

func toCustomerPage(p *service.TicketPage) customerTicketPage {
	items := make([]customerTicket, 0, len(p.Items))
	for i := range p.Items {
		items = append(items, toCustomerTicket(&p.Items[i]))
	}
	return customerTicketPage{Items: items, Page: p.Page, Limit: p.Limit, Total: p.Total}
}
