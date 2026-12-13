package http

import (
	"math"
	"strconv"
	"sync"
	"time"

	"FlashHelper/internal/domain"

	"github.com/gin-gonic/gin"
)

type loginWindow struct {
	count int
	reset time.Time
}
type loginLimiter struct {
	mu          sync.Mutex
	windows     map[string]loginWindow
	nextCleanup time.Time
	now         func() time.Time
}

func newLoginLimiter(now func() time.Time) *loginLimiter {
	return &loginLimiter{windows: map[string]loginWindow{}, now: now}
}

func (l *loginLimiter) allow(ip string) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if !now.Before(l.nextCleanup) {
		for key, window := range l.windows {
			if !now.Before(window.reset) {
				delete(l.windows, key)
			}
		}
		l.nextCleanup = now.Add(time.Minute)
	}
	window := l.windows[ip]
	if !now.Before(window.reset) {
		window = loginWindow{reset: now.Add(time.Minute)}
	}
	if window.count >= 10 {
		return false, int(math.Max(1, math.Ceil(window.reset.Sub(now).Seconds())))
	}
	window.count++
	l.windows[ip] = window
	return true, 0
}

func (h *AuthHandler) LimitLogin(c *gin.Context) {
	if allowed, retry := h.limiter.allow(c.ClientIP()); !allowed {
		c.Header("Retry-After", strconv.Itoa(retry))
		WriteError(c, &domain.Error{Kind: domain.RateLimited, Code: "RATE_LIMITED", Message: "Too many sign-in attempts. Try again later."})
		return
	}
	c.Next()
}
