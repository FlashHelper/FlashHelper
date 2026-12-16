package http

import (
	"context"
	"net/http"

	"FlashHelper/internal/domain"

	"github.com/gin-gonic/gin"
)

type AccountService interface {
	Delete(context.Context, domain.Session, string) error
}
type AccountHandler struct{ service AccountService }

func NewAccountHandler(service AccountService) *AccountHandler {
	return &AccountHandler{service: service}
}

func (h *AccountHandler) Delete(c *gin.Context) {
	if _, err := readQuery(c); err != nil {
		WriteError(c, err)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	token, err := decodeIDToken(c)
	if err != nil {
		WriteError(c, err)
		return
	}
	if err := h.service.Delete(c.Request.Context(), c.MustGet(sessionKey).(domain.Session), token); err != nil {
		WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
