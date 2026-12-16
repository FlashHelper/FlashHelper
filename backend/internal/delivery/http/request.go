package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"time"

	"FlashHelper/internal/domain"

	"github.com/gin-gonic/gin"
)

type RequestService interface {
	Create(context.Context, domain.Session, string, domain.CreateRequestInput) (domain.HelpRequest, error)
}

type RequestHandler struct{ service RequestService }

func NewRequestHandler(service RequestService) *RequestHandler {
	return &RequestHandler{service: service}
}

func (h *RequestHandler) Create(c *gin.Context) {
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
	input, err := decodeCreateRequest(fields)
	if err != nil {
		WriteError(c, err)
		return
	}
	result, err := h.service.Create(c.Request.Context(), c.MustGet(sessionKey).(domain.Session), keys[0], input)
	if err != nil {
		WriteError(c, err)
		return
	}
	c.JSON(http.StatusCreated, requestResponse(result))
}

func decodeCreateRequest(fields map[string]json.RawMessage) (domain.CreateRequestInput, error) {
	input := domain.CreateRequestInput{Category: "small_task", EstimatedMinutes: 10}
	for name, raw := range fields {
		var target any
		switch name {
		case "title":
			target = &input.Title
		case "description":
			target = &input.Description
		case "category":
			target = &input.Category
		case "estimated_minutes":
			target = &input.EstimatedMinutes
		case "location":
			var location map[string]json.RawMessage
			if err := json.Unmarshal(raw, &location); err != nil || location == nil {
				return input, invalidInput("location must be an object.")
			}
			for field, value := range location {
				if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
					return input, invalidInput("Location fields cannot be null.")
				}
				switch field {
				case "location_id":
					target = &input.LocationID
				case "meeting_details":
					target = &input.MeetingDetails
				default:
					return input, invalidInput("Unknown location field; use catalog location_id and meeting_details.")
				}
				if err := json.Unmarshal(value, target); err != nil {
					return input, invalidInput("Invalid location field type.")
				}
			}
			continue
		default:
			return input, invalidInput("Unknown or protected request field.")
		}
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return input, invalidInput("Request fields cannot be null.")
		}
		if err := json.Unmarshal(raw, target); err != nil {
			return input, invalidInput("Invalid request field type.")
		}
	}
	_, err := input.Normalize()
	return input, err
}

type requestLocationResponse struct {
	LocationID          int64         `json:"location_id"`
	Campus              string        `json:"campus"`
	ApproximateLabel    string        `json:"approximate_label"`
	ApproximateLocation pointResponse `json:"approximate_location"`
	MeetingDetails      *string       `json:"meeting_details,omitempty"`
}

type helpRequestResponse struct {
	ID                  int64                   `json:"id"`
	Title               string                  `json:"title"`
	Description         string                  `json:"description"`
	Category            string                  `json:"category"`
	EstimatedMinutes    int                     `json:"estimated_minutes"`
	Status              string                  `json:"status"`
	Requester           publicUserResponse      `json:"requester"`
	Helper              *publicUserResponse     `json:"helper"`
	Location            requestLocationResponse `json:"location"`
	RewardPoints        int                     `json:"reward_points"`
	CreatedAt           time.Time               `json:"created_at"`
	ExpiresAt           time.Time               `json:"expires_at"`
	AcceptedAt          *time.Time              `json:"accepted_at"`
	HelperDoneAt        *time.Time              `json:"helper_done_at"`
	CompletedAt         *time.Time              `json:"completed_at"`
	ClosedAt            *time.Time              `json:"closed_at"`
	DisputedFromStatus  *string                 `json:"disputed_from_status"`
	NotifiedHelperCount *int                    `json:"notified_helper_count,omitempty"`
	DistanceMeters      *float64                `json:"distance_m,omitempty"`
}

func utcTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	utc := value.UTC()
	return &utc
}

func requestResponse(r domain.HelpRequest) helpRequestResponse {
	result := helpRequestResponse{ID: r.ID, Title: r.Input.Title, Description: r.Input.Description, Category: r.Input.Category,
		EstimatedMinutes: r.Input.EstimatedMinutes, Status: r.Status, Requester: publicUserView(r.Requester), RewardPoints: domain.RequestPoints, DistanceMeters: r.DistanceMeters,
		Location: requestLocationResponse{LocationID: r.Location.ID, Campus: r.Location.Campus, ApproximateLabel: r.Location.Name,
			ApproximateLocation: pointResponse{Latitude: r.Location.Position.Latitude, Longitude: r.Location.Position.Longitude}, MeetingDetails: r.MeetingDetails},
		CreatedAt: r.CreatedAt.UTC(), ExpiresAt: r.ExpiresAt.UTC(), AcceptedAt: utcTime(r.AcceptedAt), HelperDoneAt: utcTime(r.HelperDoneAt),
		CompletedAt: utcTime(r.CompletedAt), ClosedAt: utcTime(r.ClosedAt), DisputedFromStatus: r.DisputedFromStatus}
	if r.ShowNotifiedHelperCount {
		count := r.NotifiedHelperCount
		result.NotifiedHelperCount = &count
	}
	if r.Helper != nil {
		helper := publicUserView(*r.Helper)
		result.Helper = &helper
	}
	return result
}
