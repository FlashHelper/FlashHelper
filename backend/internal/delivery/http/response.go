package http

import (
	"errors"
	"net/http"

	"FlashHelper/internal/domain"

	"github.com/gin-gonic/gin"
)

type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func WriteError(c *gin.Context, err error) {
	var business *domain.Error
	status := http.StatusInternalServerError
	response := ErrorResponse{Code: "INTERNAL_ERROR", Message: "An internal error occurred."}
	if errors.As(err, &business) {
		switch business.Kind {
		case domain.InvalidInput:
			status = http.StatusBadRequest
		case domain.Unauthorized:
			status = http.StatusUnauthorized
		case domain.Forbidden:
			status = http.StatusForbidden
		case domain.NotFound:
			status = http.StatusNotFound
		case domain.Conflict:
			status = http.StatusConflict
		case domain.RateLimited:
			status = http.StatusTooManyRequests
		}
		if status != http.StatusInternalServerError {
			response = ErrorResponse{Code: business.Code, Message: business.Message}
		}
	}
	if status == http.StatusInternalServerError {
		// Kept for the error reporter only; never serialized into the response.
		_ = c.Error(err)
	}
	c.AbortWithStatusJSON(status, response)
}
