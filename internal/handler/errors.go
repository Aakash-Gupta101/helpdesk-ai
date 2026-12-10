package handler

import (
	"errors"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"go.uber.org/zap"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/middleware"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/service"
)

func respondError(c *gin.Context, status int, code, message string, details map[string]string) {
	middleware.AbortWithError(c, status, code, message, details)
}

// respondBindError turns JSON/query binding errors into 400 with one message per field.
func respondBindError(c *gin.Context, err error) {
	var verrs validator.ValidationErrors
	if !errors.As(err, &verrs) {
		respondError(c, http.StatusBadRequest, "validation_error", "invalid request body", nil)
		return
	}
	details := make(map[string]string, len(verrs))
	for _, fe := range verrs {
		details[fe.Field()] = fieldMessage(fe)
	}
	respondError(c, http.StatusBadRequest, "validation_error", "invalid input", details)
}

// respondServiceError maps service errors to status codes. Anything unknown
// is logged with full detail and returned as a generic 500, so raw database
// or LLM errors never reach the client.
func respondServiceError(c *gin.Context, err error) {
	var verr *service.ValidationError
	switch {
	case errors.As(err, &verr):
		respondError(c, http.StatusBadRequest, "validation_error", "invalid input", map[string]string{verr.Field: verr.Message})
	case errors.Is(err, model.ErrNotFound):
		respondError(c, http.StatusNotFound, "not_found", "resource not found", nil)
	case errors.Is(err, service.ErrInvalidCredentials):
		respondError(c, http.StatusUnauthorized, "invalid_credentials", err.Error(), nil)
	case errors.Is(err, service.ErrInvalidToken):
		respondError(c, http.StatusUnauthorized, "invalid_token", err.Error(), nil)
	case errors.Is(err, service.ErrForbidden):
		respondError(c, http.StatusForbidden, "forbidden", "you do not have access to this action", nil)
	case errors.Is(err, service.ErrEmailTaken),
		errors.Is(err, service.ErrTicketClosed),
		errors.Is(err, service.ErrDraftNotPending),
		errors.Is(err, service.ErrTriageRunning):
		respondError(c, http.StatusConflict, "conflict", err.Error(), nil)
	case errors.Is(err, service.ErrQueueFull):
		respondError(c, http.StatusServiceUnavailable, "queue_full", err.Error(), nil)
	default:
		middleware.LoggerFrom(c).Error("request failed", zap.Error(err))
		respondError(c, http.StatusInternalServerError, "internal_error", "internal server error", nil)
	}
}

func fieldMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "is required"
	case "email":
		return "must be a valid email"
	case "min":
		return "must be at least " + fe.Param()
	case "max":
		return "must be at most " + fe.Param()
	case "oneof":
		return "must be one of: " + strings.ReplaceAll(fe.Param(), " ", ", ")
	default:
		return "is invalid"
	}
}

// useJSONFieldNames makes validation errors name fields as the client sends
// them ("password"), not as Go names them ("Password").
func useJSONFieldNames() {
	v, ok := binding.Validator.Engine().(*validator.Validate)
	if !ok {
		return
	}
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		for _, tag := range []string{"json", "form"} {
			if name := strings.SplitN(f.Tag.Get(tag), ",", 2)[0]; name != "" && name != "-" {
				return name
			}
		}
		return f.Name
	})
}

// parseID reads a positive numeric path parameter such as :id.
func parseID(c *gin.Context, name string) (uint, bool) {
	id, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil || id == 0 {
		respondError(c, http.StatusBadRequest, "invalid_id", "invalid "+name, nil)
		return 0, false
	}
	return uint(id), true
}
