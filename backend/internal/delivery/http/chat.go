package http

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"FlashHelper/internal/domain"

	"github.com/gin-gonic/gin"
)

type ChatService interface {
	List(context.Context, domain.Session, int64, domain.Page) (domain.MessageList, error)
	Send(context.Context, domain.Session, int64, string, string) (domain.Message, error)
}
type ChatHandler struct{ service ChatService }

func NewChatHandler(service ChatService) *ChatHandler { return &ChatHandler{service: service} }

type messageResponse struct {
	ID        int64              `json:"id"`
	RequestID int64              `json:"request_id"`
	Sender    publicUserResponse `json:"sender"`
	Text      string             `json:"text"`
	CreatedAt time.Time          `json:"created_at"`
}

func messageView(m domain.Message) messageResponse {
	return messageResponse{ID: m.ID, RequestID: m.RequestID, Sender: publicUserView(m.Sender), Text: m.Text, CreatedAt: m.CreatedAt.UTC()}
}

func (h *ChatHandler) List(c *gin.Context) {
	id, err := ParseID(c.Param("request_id"))
	if err != nil {
		WriteError(c, err)
		return
	}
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
	result, err := h.service.List(c.Request.Context(), c.MustGet(sessionKey).(domain.Session), id, page)
	if err != nil {
		WriteError(c, err)
		return
	}
	items := make([]messageResponse, 0, len(result.Items))
	for _, m := range result.Items {
		items = append(items, messageView(m))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": result.Total})
}
func (h *ChatHandler) Send(c *gin.Context) {
	id, err := ParseID(c.Param("request_id"))
	if err != nil {
		WriteError(c, err)
		return
	}
	if _, err := readQuery(c); err != nil {
		WriteError(c, err)
		return
	}
	keys := c.Request.Header.Values("Idempotency-Key")
	if len(keys) != 1 {
		WriteError(c, invalidInput("Supply exactly one Idempotency-Key header."))
		return
	}
	if err := domain.ValidateIdempotencyKey(keys[0]); err != nil {
		WriteError(c, err)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	var fields map[string]json.RawMessage
	if err := DecodeJSON(c, &fields); err != nil {
		WriteError(c, err)
		return
	}
	var text *string
	if len(fields) != 1 || fields["text"] == nil {
		WriteError(c, invalidInput("Supply only the required text field."))
		return
	}
	if err := json.Unmarshal(fields["text"], &text); err != nil || text == nil {
		WriteError(c, invalidInput("text must be a string."))
		return
	}
	if err := domain.ValidateMessageText(*text); err != nil {
		WriteError(c, err)
		return
	}
	m, err := h.service.Send(c.Request.Context(), c.MustGet(sessionKey).(domain.Session), id, keys[0], *text)
	if err != nil {
		WriteError(c, err)
		return
	}
	c.JSON(http.StatusCreated, messageView(m))
}
