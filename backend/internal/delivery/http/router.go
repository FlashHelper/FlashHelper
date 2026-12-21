package http

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	_ "FlashHelper/docs"
	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func NewRouter(cfg *config.Config, auth *AuthHandler, profiles *ProfileHandler, requests *RequestHandler, lifecycle *LifecycleHandler, queries *QueryHandler, chat *ChatHandler, notifications *NotificationHandler, reviews *ReviewHandler, reports *ReportHandler, accounts *AccountHandler, health HealthChecker, reporter ErrorReporter) *gin.Engine {
	if reporter == nil {
		reporter = noopReporter{}
	}
	r := gin.New()
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		panic("invalid TRUSTED_PROXIES configuration")
	}
	r.Use(gin.LoggerWithConfig(gin.LoggerConfig{SkipQueryString: true}), recoverErrors(reporter))
	if len(cfg.CORSOrigins) > 0 {
		r.Use(corsMiddleware(cfg.CORSOrigins))
	}
	r.HandleMethodNotAllowed = true
	r.NoRoute(func(c *gin.Context) {
		c.AbortWithStatusJSON(http.StatusNotFound, ErrorResponse{Code: "NOT_FOUND", Message: "Resource not found."})
	})
	r.NoMethod(func(c *gin.Context) {
		c.AbortWithStatusJSON(http.StatusMethodNotAllowed, ErrorResponse{Code: "METHOD_NOT_ALLOWED", Message: "Method not allowed."})
	})
	r.GET("/health", healthHandler(health))
	r.GET("/api/docs", func(c *gin.Context) { c.Redirect(http.StatusMovedPermanently, "/api/docs/index.html") })
	r.GET("/api/docs/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	api := r.Group("/api/v1")
	api.POST("/auth/google", auth.LimitLogin, auth.Login)
	api.POST("/auth/logout", auth.RequireSession, auth.Logout)
	api.GET("/me", auth.RequireSession, profiles.Get)
	api.PATCH("/me", auth.RequireSession, profiles.Patch)
	api.DELETE("/me", auth.RequireSession, accounts.Delete)
	api.GET("/locations", auth.RequireSession, profiles.Locations)
	api.POST("/requests", auth.RequireSession, requests.Create)
	api.GET("/requests", auth.RequireSession, queries.List)
	api.GET("/requests/:request_id", auth.RequireSession, queries.Detail)
	api.GET("/me/points", auth.RequireSession, queries.Wallet)
	api.GET("/me/contacts", auth.RequireSession, queries.Contacts)
	api.GET("/requests/:request_id/messages", auth.RequireSession, chat.List)
	api.POST("/requests/:request_id/messages", auth.RequireSession, chat.Send)
	api.GET("/notifications", auth.RequireSession, notifications.List)
	api.PATCH("/notifications/read", auth.RequireSession, notifications.MarkRead)
	api.GET("/requests/:request_id/reviews", auth.RequireSession, reviews.List)
	api.POST("/requests/:request_id/reviews", auth.RequireSession, reviews.Create)
	api.GET("/requests/:request_id/reports", auth.RequireSession, reports.List)
	api.POST("/requests/:request_id/reports", auth.RequireSession, reports.Create)
	for _, action := range []domain.RequestAction{domain.AcceptRequest, domain.WithdrawRequest, domain.MarkRequestDone, domain.CompleteRequest, domain.CancelRequest} {
		api.POST("/requests/:request_id/"+string(action), auth.RequireSession, lifecycle.Action(action))
	}
	return r
}

func corsMiddleware(origins []string) gin.HandlerFunc {
	// Config permits explicit HTTP(S) origins only. Match the CORS adapter's
	// normalization and same-origin exception before it commits a bare 403.
	allowed := make([]string, len(origins))
	for i, origin := range origins {
		allowed[i] = strings.ToLower(strings.TrimSpace(origin))
	}
	handle := cors.New(cors.Config{
		AllowOrigins: allowed,
		AllowMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders: []string{"Origin", "Content-Type", "Accept", "Authorization", "Idempotency-Key"},
	})
	return func(c *gin.Context) {
		origin, host := c.GetHeader("Origin"), c.Request.Host
		if origin != "" && origin != "http://"+host && origin != "https://"+host && !slices.Contains(allowed, origin) {
			WriteError(c, &domain.Error{Kind: domain.Forbidden, Code: "FORBIDDEN", Message: "Origin is not allowed."})
			return
		}
		handle(c)
	}
}

func recoverErrors(reporter ErrorReporter) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recover() != nil {
				// Panic values and request dumps may contain private data.
				log.Error().Msg("HTTP handler panicked")
				cause := errors.New("HTTP handler panicked")
				// Reported inside the deferred call so the stack trace still shows the panicking handler.
				reporter.Report(c.Request.Method, c.FullPath(), http.StatusInternalServerError, cause)
				WriteError(c, cause)
			}
		}()
		c.Next()
		if status := c.Writer.Status(); status >= http.StatusInternalServerError {
			// Report the error type only: error texts can contain SQL details or personal data.
			cause := fmt.Errorf("HTTP %d response", status)
			if last := c.Errors.Last(); last != nil {
				cause = fmt.Errorf("HTTP %d response caused by %T", status, last.Err)
			}
			reporter.Report(c.Request.Method, c.FullPath(), status, cause)
		}
	}
}
