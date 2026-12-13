package http

import (
	"context"
	"net/http"
	"strings"
	"time"

	"FlashHelper/internal/domain"
	"FlashHelper/internal/usecase"

	"github.com/gin-gonic/gin"
)

type Authentication interface {
	SignIn(context.Context, string) (usecase.AuthSession, error)
	Authenticate(context.Context, string) (domain.Session, error)
	Logout(context.Context, domain.Session) error
}

type AuthHandler struct {
	service Authentication
	limiter *loginLimiter
}

func NewAuthHandler(service Authentication, now func() time.Time) *AuthHandler {
	return &AuthHandler{service: service, limiter: newLoginLimiter(now)}
}

func (h *AuthHandler) Login(c *gin.Context) {
	var input struct {
		IDToken string `json:"id_token"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if err := DecodeJSON(c, &input); err != nil {
		WriteError(c, err)
		return
	}
	if strings.TrimSpace(input.IDToken) == "" {
		WriteError(c, invalidInput("id_token is required."))
		return
	}
	result, err := h.service.SignIn(c.Request.Context(), input.IDToken)
	if err != nil {
		WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"access_token": result.AccessToken, "token_type": "Bearer", "expires_in": 3600, "user": profileResponse(result.User)})
}

const sessionKey = "flashhelper.session"

func (h *AuthHandler) RequireSession(c *gin.Context) {
	header := c.Request.Header.Values("Authorization")
	if len(header) != 1 {
		WriteError(c, domain.InvalidToken())
		return
	}
	parts := strings.Fields(header[0])
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		WriteError(c, domain.InvalidToken())
		return
	}
	session, err := h.service.Authenticate(c.Request.Context(), parts[1])
	if err != nil {
		WriteError(c, err)
		return
	}
	c.Set(sessionKey, session)
	c.Next()
}

func (h *AuthHandler) Logout(c *gin.Context) {
	session := c.MustGet(sessionKey).(domain.Session)
	if err := h.service.Logout(c.Request.Context(), session); err != nil {
		WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type meResponse struct {
	ID                       int64          `json:"id"`
	Email                    string         `json:"email"`
	Nickname                 *string        `json:"nickname"`
	RealName                 *string        `json:"real_name"`
	DisplayName              string         `json:"display_name"`
	DisplayIdentity          string         `json:"display_identity"`
	HomeCampus               *string        `json:"home_campus"`
	IsVerified               bool           `json:"is_verified"`
	ProfileCompleted         bool           `json:"profile_completed"`
	ShareApproximateLocation bool           `json:"share_approximate_location"`
	NotificationsEnabled     bool           `json:"notifications_enabled"`
	AvailableToHelp          bool           `json:"available_to_help"`
	ApproximateLocation      *pointResponse `json:"approximate_location"`
	LocationUpdatedAt        *time.Time     `json:"location_updated_at"`
	AvailableLocationID      *int64         `json:"available_location_id"`
}

type pointResponse struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func profileResponse(user domain.AuthUser) meResponse {
	var name string
	if user.DisplayIdentity == "real_name" {
		if user.RealName != nil {
			name = *user.RealName
		}
	} else if user.Nickname != nil {
		name = *user.Nickname
	}
	result := meResponse{ID: user.ID, Email: user.Email, Nickname: user.Nickname, RealName: user.RealName, DisplayName: name,
		DisplayIdentity: user.DisplayIdentity, HomeCampus: user.HomeCampus, IsVerified: true, ProfileCompleted: user.ProfileCompleted(),
		ShareApproximateLocation: user.ShareApproximateLocation, NotificationsEnabled: user.NotificationsEnabled, AvailableToHelp: user.AvailableToHelp,
		AvailableLocationID: user.AvailableLocationID}
	if user.ApproximateLocation != nil {
		result.ApproximateLocation = &pointResponse{Latitude: user.ApproximateLocation.Latitude, Longitude: user.ApproximateLocation.Longitude}
	}
	if user.LocationUpdatedAt != nil {
		utc := user.LocationUpdatedAt.UTC()
		result.LocationUpdatedAt = &utc
	}
	return result
}
