package service

import "errors"

// Errors the handlers turn into HTTP status codes (see handler/errors.go).
var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidToken       = errors.New("invalid or expired token")
	ErrEmailTaken         = errors.New("email already registered")
	ErrForbidden          = errors.New("forbidden")
	ErrTicketClosed       = errors.New("ticket is closed")
	ErrDraftNotPending    = errors.New("draft is not waiting for review")
	ErrTriageRunning      = errors.New("triage is already running for this ticket")
	ErrQueueFull          = errors.New("triage queue is full, try again later")
)

// ValidationError is a rule broken by the request data, such as an assignee
// who is not staff. Handlers return it as 400 with the field name in details.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Field + ": " + e.Message
}
