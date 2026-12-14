package http

import (
	"context"
	"io"
	"net/http"

	"FlashHelper/internal/domain"

	"github.com/gin-gonic/gin"
)

type LifecycleService interface {
	Act(context.Context, domain.Session, int64, domain.RequestAction) (domain.HelpRequest, error)
}
type LifecycleHandler struct{ service LifecycleService }

func NewLifecycleHandler(service LifecycleService) *LifecycleHandler {
	return &LifecycleHandler{service: service}
}

func (h *LifecycleHandler) Action(action domain.RequestAction) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := ParseID(c.Param("request_id"))
		if err != nil {
			WriteError(c, err)
			return
		}
		// Actions have no client-controlled state/body. Reject payloads instead
		// of silently accepting a supplied helper, amount or status.
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1)
		body, err := io.ReadAll(c.Request.Body)
		if err != nil || len(body) != 0 {
			WriteError(c, invalidInput("This action does not accept a request body."))
			return
		}
		result, err := h.service.Act(c.Request.Context(), c.MustGet(sessionKey).(domain.Session), id, action)
		if err != nil {
			WriteError(c, err)
			return
		}
		if action == domain.WithdrawRequest {
			c.Status(http.StatusNoContent)
			return
		}
		c.JSON(http.StatusOK, requestResponse(result))
	}
}
