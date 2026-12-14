package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"FlashHelper/internal/domain"

	"github.com/gin-gonic/gin"
)

type ProfileService interface {
	Get(context.Context, domain.Session) (domain.AuthUser, error)
	Patch(context.Context, domain.Session, domain.ProfilePatch) (domain.AuthUser, error)
	Locations(context.Context, string, string) ([]domain.Location, error)
}

type ProfileHandler struct{ service ProfileService }

func NewProfileHandler(service ProfileService) *ProfileHandler {
	return &ProfileHandler{service: service}
}

func (h *ProfileHandler) Get(c *gin.Context) {
	u, err := h.service.Get(c.Request.Context(), c.MustGet(sessionKey).(domain.Session))
	if err != nil {
		WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, profileResponse(u))
}

func (h *ProfileHandler) Patch(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	var fields map[string]json.RawMessage
	if err := DecodeJSON(c, &fields); err != nil {
		WriteError(c, err)
		return
	}
	patch, err := decodeProfilePatch(fields)
	if err != nil {
		WriteError(c, err)
		return
	}
	u, err := h.service.Patch(c.Request.Context(), c.MustGet(sessionKey).(domain.Session), patch)
	if err != nil {
		WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, profileResponse(u))
}

func decodeProfilePatch(fields map[string]json.RawMessage) (domain.ProfilePatch, error) {
	var patch domain.ProfilePatch
	for name, raw := range fields {
		var target any
		switch name {
		case "nickname":
			target = &patch.Nickname
		case "real_name":
			target = &patch.RealName
		case "display_identity":
			target = &patch.DisplayIdentity
		case "home_campus":
			target = &patch.HomeCampus
		case "share_approximate_location":
			target = &patch.ShareApproximateLocation
		case "notifications_enabled":
			target = &patch.NotificationsEnabled
		case "available_to_help":
			target = &patch.AvailableToHelp
		case "available_location_id":
			target = &patch.LocationID
			patch.LocationSupplied = true
		default:
			return patch, invalidInput("Unknown or protected profile field.")
		}
		if name != "available_location_id" && bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return patch, invalidInput("Only available_location_id may be null.")
		}
		if err := json.Unmarshal(raw, target); err != nil {
			return patch, invalidInput("Invalid profile field type.")
		}
	}
	return patch, patch.Validate()
}

type locationResponse struct {
	ID                  int64         `json:"id"`
	Campus              string        `json:"campus"`
	Name                string        `json:"name"`
	ApproximateLocation pointResponse `json:"approximate_location"`
}

func (h *ProfileHandler) Locations(c *gin.Context) {
	query, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		WriteError(c, invalidInput("Invalid catalog query parameters."))
		return
	}
	for name, values := range query {
		if (name != "campus" && name != "q") || len(values) != 1 {
			WriteError(c, invalidInput("Use one campus and at most one q parameter."))
			return
		}
	}
	locations, err := h.service.Locations(c.Request.Context(), query.Get("campus"), query.Get("q"))
	if err != nil {
		WriteError(c, err)
		return
	}
	items := make([]locationResponse, 0, len(locations))
	for _, l := range locations {
		items = append(items, locationResponse{ID: l.ID, Campus: l.Campus, Name: l.Name,
			ApproximateLocation: pointResponse{Latitude: l.Position.Latitude, Longitude: l.Position.Longitude}})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// Public DTO deliberately contains no private account/profile fields.
type publicUserResponse struct {
	ID            int64    `json:"id"`
	DisplayName   string   `json:"display_name"`
	IsVerified    bool     `json:"is_verified"`
	RatingAverage *float64 `json:"rating_average"`
	RatingCount   int      `json:"rating_count"`
}

func publicProfileResponse(u domain.AuthUser, ratingAverage *float64, ratingCount int) publicUserResponse {
	return publicUserResponse{ID: u.ID, DisplayName: u.DisplayName(), IsVerified: true, RatingAverage: ratingAverage, RatingCount: ratingCount}
}
