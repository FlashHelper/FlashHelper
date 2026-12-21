package http

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

const healthTimeout = 3 * time.Second

// HealthChecker reports whether the service's required dependencies are reachable.
type HealthChecker interface {
	Ping(context.Context) error
}

// ErrorReporter receives server failures. The cause must not contain request or personal data.
type ErrorReporter interface {
	Report(method, route string, status int, cause error)
}

type noopReporter struct{}

func (noopReporter) Report(string, string, int, error) {}

type healthResponse struct {
	Status string `json:"status"`
}

func healthHandler(checker HealthChecker) gin.HandlerFunc {
	return func(c *gin.Context) {
		if checker == nil {
			c.JSON(http.StatusServiceUnavailable, healthResponse{Status: "unavailable"})
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), healthTimeout)
		defer cancel()
		if err := checker.Ping(ctx); err != nil {
			log.Error().Msg("health check failed: database unreachable")
			c.JSON(http.StatusServiceUnavailable, healthResponse{Status: "unavailable"})
			return
		}
		c.JSON(http.StatusOK, healthResponse{Status: "ok"})
	}
}
