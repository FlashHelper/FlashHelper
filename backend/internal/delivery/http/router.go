package http

import (
	"errors"
	"net/http"

	_ "FlashHelper/docs"
	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func NewRouter(cfg *config.Config, auth *AuthHandler, profiles *ProfileHandler, requests *RequestHandler, lifecycle *LifecycleHandler, queries *QueryHandler, chat *ChatHandler) *gin.Engine {
	r := gin.New()
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		panic("invalid TRUSTED_PROXIES configuration")
	}
	r.Use(gin.Logger(), recoverErrors)
	if len(cfg.CORSOrigins) > 0 {
		r.Use(cors.New(cors.Config{
			AllowOrigins: cfg.CORSOrigins,
			AllowMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
			AllowHeaders: []string{"Origin", "Content-Type", "Accept", "Authorization", "Idempotency-Key"},
		}))
	}
	r.HandleMethodNotAllowed = true
	r.NoRoute(func(c *gin.Context) {
		c.AbortWithStatusJSON(http.StatusNotFound, ErrorResponse{Code: "NOT_FOUND", Message: "Resource not found."})
	})
	r.NoMethod(func(c *gin.Context) {
		c.AbortWithStatusJSON(http.StatusMethodNotAllowed, ErrorResponse{Code: "METHOD_NOT_ALLOWED", Message: "Method not allowed."})
	})
	r.GET("/api/docs", func(c *gin.Context) { c.Redirect(http.StatusMovedPermanently, "/api/docs/index.html") })
	r.GET("/api/docs/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	api := r.Group("/api/v1")
	api.POST("/auth/google", auth.LimitLogin, auth.Login)
	api.POST("/auth/logout", auth.RequireSession, auth.Logout)
	api.GET("/me", auth.RequireSession, profiles.Get)
	api.PATCH("/me", auth.RequireSession, profiles.Patch)
	api.GET("/locations", auth.RequireSession, profiles.Locations)
	api.POST("/requests", auth.RequireSession, requests.Create)
	api.GET("/requests", auth.RequireSession, queries.List)
	api.GET("/requests/:request_id", auth.RequireSession, queries.Detail)
	api.GET("/me/points", auth.RequireSession, queries.Wallet)
	api.GET("/me/contacts", auth.RequireSession, queries.Contacts)
	api.GET("/requests/:request_id/messages", auth.RequireSession, chat.List)
	api.POST("/requests/:request_id/messages", auth.RequireSession, chat.Send)
	for _, action := range []domain.RequestAction{domain.AcceptRequest, domain.WithdrawRequest, domain.MarkRequestDone, domain.CompleteRequest, domain.CancelRequest} {
		api.POST("/requests/:request_id/"+string(action), auth.RequireSession, lifecycle.Action(action))
	}
	return r
}

func recoverErrors(c *gin.Context) {
	defer func() {
		if recover() != nil {
			// Panic values and request dumps may contain private data.
			log.Error().Msg("HTTP handler panicked")
			WriteError(c, errors.New("HTTP handler panicked"))
		}
	}()
	c.Next()
}
