package http

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"FlashHelper/internal/domain"

	"github.com/gin-gonic/gin"
)

type ReviewService interface {
	List(context.Context, domain.Session, int64) (domain.ReviewList, error)
	Create(context.Context, domain.Session, int64, string, domain.ReviewInput) (domain.Review, error)
}

type ReviewHandler struct{ service ReviewService }

func NewReviewHandler(service ReviewService) *ReviewHandler { return &ReviewHandler{service: service} }

type reviewResponse struct {
	ID           int64              `json:"id"`
	RequestID    int64              `json:"request_id"`
	Reviewer     publicUserResponse `json:"reviewer"`
	Reviewee     publicUserResponse `json:"reviewee"`
	Rating       int                `json:"rating"`
	FeedbackText string             `json:"feedback_text"`
	CreatedAt    time.Time          `json:"created_at"`
}

func reviewView(v domain.Review) reviewResponse {
	return reviewResponse{ID: v.ID, RequestID: v.RequestID, Reviewer: publicUserView(v.Reviewer), Reviewee: publicUserView(v.Reviewee),
		Rating: v.Input.Rating, FeedbackText: v.Input.FeedbackText, CreatedAt: v.CreatedAt.UTC()}
}

func (h *ReviewHandler) List(c *gin.Context) {
	id, err := ParseID(c.Param("request_id"))
	if err != nil {
		WriteError(c, err)
		return
	}
	if _, err := readQuery(c); err != nil {
		WriteError(c, err)
		return
	}
	result, err := h.service.List(c.Request.Context(), c.MustGet(sessionKey).(domain.Session), id)
	if err != nil {
		WriteError(c, err)
		return
	}
	items := make([]reviewResponse, 0, len(result.Items))
	for _, v := range result.Items {
		items = append(items, reviewView(v))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": result.Total})
}

func (h *ReviewHandler) Create(c *gin.Context) {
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
		if name != "rating" && name != "feedback_text" {
			WriteError(c, invalidInput("Supply only rating and optional feedback_text."))
			return
		}
	}
	var rating *int
	if err := json.Unmarshal(fields["rating"], &rating); err != nil || rating == nil {
		WriteError(c, invalidInput("rating is required and must be an integer."))
		return
	}
	input := domain.ReviewInput{Rating: *rating}
	if raw, supplied := fields["feedback_text"]; supplied {
		var text *string
		if err := json.Unmarshal(raw, &text); err != nil || text == nil {
			WriteError(c, invalidInput("feedback_text must be a string."))
			return
		}
		input.FeedbackText = *text
	}
	input, err = input.Normalize()
	if err != nil {
		WriteError(c, err)
		return
	}
	v, err := h.service.Create(c.Request.Context(), c.MustGet(sessionKey).(domain.Session), id, keys[0], input)
	if err != nil {
		WriteError(c, err)
		return
	}
	c.JSON(http.StatusCreated, reviewView(v))
}
