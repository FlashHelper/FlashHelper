package http

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"FlashHelper/internal/domain"

	"github.com/gin-gonic/gin"
)

type NotificationService interface {
	List(context.Context, domain.Session, domain.Page) (domain.NotificationList, error)
	MarkRead(context.Context, domain.Session, []int64) error
}

type NotificationHandler struct{ service NotificationService }

func NewNotificationHandler(service NotificationService) *NotificationHandler {
	return &NotificationHandler{service: service}
}

type notificationResponse struct {
	ID        int64      `json:"id"`
	Type      string     `json:"type"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	RequestID *int64     `json:"request_id"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
}

func (h *NotificationHandler) List(c *gin.Context) {
	query, err := readQuery(c, "limit", "offset")
	if err != nil {
		WriteError(c, err)
		return
	}
	page, err := queryPage(query)
	if err != nil {
		WriteError(c, err)
		return
	}
	result, err := h.service.List(c.Request.Context(), c.MustGet(sessionKey).(domain.Session), page)
	if err != nil {
		WriteError(c, err)
		return
	}
	items := make([]notificationResponse, 0, len(result.Items))
	for _, n := range result.Items {
		var readAt *time.Time
		if n.ReadAt != nil {
			utc := n.ReadAt.UTC()
			readAt = &utc
		}
		items = append(items, notificationResponse{ID: n.ID, Type: n.Type, Title: n.Title, Body: n.Body,
			RequestID: n.RequestID, ReadAt: readAt, CreatedAt: n.CreatedAt.UTC()})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": result.Total, "unread_count": result.UnreadCount})
}

func (h *NotificationHandler) MarkRead(c *gin.Context) {
	if _, err := readQuery(c); err != nil {
		WriteError(c, err)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	var fields map[string]json.RawMessage
	if err := DecodeJSON(c, &fields); err != nil {
		WriteError(c, err)
		return
	}
	var ids []int64
	if len(fields) != 1 || fields["ids"] == nil {
		WriteError(c, invalidInput("Supply only the required ids field."))
		return
	}
	if err := json.Unmarshal(fields["ids"], &ids); err != nil || ids == nil {
		WriteError(c, invalidInput("ids must be an array of positive safe integers."))
		return
	}
	if err := domain.ValidateNotificationIDs(ids); err != nil {
		WriteError(c, err)
		return
	}
	if err := h.service.MarkRead(c.Request.Context(), c.MustGet(sessionKey).(domain.Session), ids); err != nil {
		WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
