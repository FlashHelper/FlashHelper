package http

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"FlashHelper/internal/domain"

	"github.com/gin-gonic/gin"
)

type ReportService interface {
	List(context.Context, domain.Session, int64, domain.Page) (domain.ReportList, error)
	Create(context.Context, domain.Session, int64, string, domain.ReportInput) (domain.Report, error)
}

type ReportHandler struct{ service ReportService }

func NewReportHandler(service ReportService) *ReportHandler { return &ReportHandler{service: service} }

type reportResponse struct {
	ID         int64      `json:"id"`
	RequestID  int64      `json:"request_id"`
	Reason     string     `json:"reason"`
	ReasonCode string     `json:"reason_code"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
	ResolvedAt *time.Time `json:"resolved_at"`
	Resolution *string    `json:"resolution"`
}

func reportView(r domain.Report) reportResponse {
	var resolved *time.Time
	if r.ResolvedAt != nil {
		utc := r.ResolvedAt.UTC()
		resolved = &utc
	}
	return reportResponse{ID: r.ID, RequestID: r.RequestID, Reason: r.Input.Reason, ReasonCode: r.Input.ReasonCode,
		Status: r.Status, CreatedAt: r.CreatedAt.UTC(), ResolvedAt: resolved, Resolution: r.Resolution}
}

func (h *ReportHandler) List(c *gin.Context) {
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
	items := make([]reportResponse, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, reportView(item))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": result.Total})
}

func (h *ReportHandler) Create(c *gin.Context) {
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
	for name := range fields {
		if name != "reason" && name != "reason_code" && name != "message_ids" {
			WriteError(c, invalidInput("Supply only reason, reason_code and optional message_ids."))
			return
		}
	}
	var input domain.ReportInput
	for _, field := range []struct {
		name  string
		value *string
	}{{"reason", &input.Reason}, {"reason_code", &input.ReasonCode}} {
		var value *string
		if err := json.Unmarshal(fields[field.name], &value); err != nil || value == nil {
			WriteError(c, invalidInput("reason and reason_code are required strings."))
			return
		}
		*field.value = *value
	}
	if raw, supplied := fields["message_ids"]; supplied {
		if err := json.Unmarshal(raw, &input.MessageIDs); err != nil || input.MessageIDs == nil {
			WriteError(c, invalidInput("message_ids must be an array of distinct positive safe integers."))
			return
		}
	}
	input, err = input.Normalize()
	if err != nil {
		WriteError(c, err)
		return
	}
	report, err := h.service.Create(c.Request.Context(), c.MustGet(sessionKey).(domain.Session), id, keys[0], input)
	if err != nil {
		WriteError(c, err)
		return
	}
	c.JSON(http.StatusCreated, reportView(report))
}
