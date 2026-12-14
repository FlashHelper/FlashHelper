package main

import (
	"time"

	"FlashHelper/internal/usecase"

	"github.com/gin-gonic/gin"
)

// Application contains the components assembled at the composition root.
type Application struct {
	Router        *gin.Engine
	Notifications *usecase.Notifications
	Lifecycle     *usecase.Lifecycle
}

func provideClock() func() time.Time { return time.Now }
