package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/middleware"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/service"
)

type createTicketRequest struct {
	Subject string `json:"subject" binding:"required,min=3,max=200"`
	Body    string `json:"body" binding:"required,max=10000"`
}

type listTicketsQuery struct {
	Status   model.Status   `form:"status" binding:"omitempty,oneof=open in_progress waiting_customer resolved closed"`
	Priority model.Priority `form:"priority" binding:"omitempty,oneof=low medium high urgent"`
	Category model.Category `form:"category" binding:"omitempty,oneof=billing technical account other"`
	Assignee string         `form:"assignee" binding:"omitempty,oneof=me"`
	Page     int            `form:"page" binding:"omitempty,min=1"`
	Limit    int            `form:"limit" binding:"omitempty,min=1,max=100"`
}

type messageRequest struct {
	Body     string `json:"body" binding:"required,max=10000"`
	Internal bool   `json:"internal"`
}

// Staff may not set "open": the course says only creation or a customer reply does.
type updateTicketRequest struct {
	Status     *model.Status   `json:"status" binding:"omitempty,oneof=in_progress waiting_customer resolved closed"`
	Priority   *model.Priority `json:"priority" binding:"omitempty,oneof=low medium high urgent"`
	Category   *model.Category `json:"category" binding:"omitempty,oneof=billing technical account other"`
	AssigneeID *uint           `json:"assignee_id"` // 0 = unassign
}

type TicketHandler struct {
	tickets *service.TicketService
}

func NewTicketHandler(tickets *service.TicketService) *TicketHandler {
	return &TicketHandler{tickets: tickets}
}

func (h *TicketHandler) create(c *gin.Context) {
	var req createTicketRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondBindError(c, err)
		return
	}
	actor := middleware.ActorFrom(c)
	ticket, err := h.tickets.Create(c.Request.Context(), actor, service.CreateTicketInput{Subject: req.Subject, Body: req.Body})
	if err != nil {
		respondServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, toCustomerTicket(ticket))
}

func (h *TicketHandler) list(c *gin.Context) {
	var q listTicketsQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		respondBindError(c, err)
		return
	}
	actor := middleware.ActorFrom(c)
	page, err := h.tickets.List(c.Request.Context(), actor, service.ListTicketsInput{
		Status: q.Status, Priority: q.Priority, Category: q.Category,
		AssignedToMe: q.Assignee == "me", Page: q.Page, Limit: q.Limit,
	})
	if err != nil {
		respondServiceError(c, err)
		return
	}
	if actor.IsStaff() {
		c.JSON(http.StatusOK, page)
		return
	}
	c.JSON(http.StatusOK, toCustomerPage(page))
}

func (h *TicketHandler) get(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	actor := middleware.ActorFrom(c)
	detail, err := h.tickets.Get(c.Request.Context(), actor, id)
	if err != nil {
		respondServiceError(c, err)
		return
	}
	if actor.IsStaff() {
		c.JSON(http.StatusOK, staffTicket{Ticket: detail.Ticket, Messages: detail.Messages})
		return
	}
	c.JSON(http.StatusOK, toCustomerDetail(detail))
}

func (h *TicketHandler) addMessage(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req messageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondBindError(c, err)
		return
	}
	actor := middleware.ActorFrom(c)
	msg, err := h.tickets.AddMessage(c.Request.Context(), actor, id, req.Body, req.Internal)
	if err != nil {
		respondServiceError(c, err)
		return
	}
	if actor.IsStaff() {
		c.JSON(http.StatusCreated, msg)
		return
	}
	c.JSON(http.StatusCreated, toCustomerMessage(*msg))
}

func (h *TicketHandler) update(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req updateTicketRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondBindError(c, err)
		return
	}
	if req.Status == nil && req.Priority == nil && req.Category == nil && req.AssigneeID == nil {
		respondError(c, http.StatusBadRequest, "validation_error", "send at least one of status, priority, category, assignee_id", nil)
		return
	}
	actor := middleware.ActorFrom(c)
	ticket, err := h.tickets.Update(c.Request.Context(), actor, id, service.UpdateTicketInput{
		Status: req.Status, Priority: req.Priority, Category: req.Category, AssigneeID: req.AssigneeID,
	})
	if err != nil {
		respondServiceError(c, err)
		return
	}
	if actor.IsStaff() {
		c.JSON(http.StatusOK, ticket)
		return
	}
	c.JSON(http.StatusOK, toCustomerTicket(ticket))
}
