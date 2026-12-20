package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/AnkitSinha0/HashVault/internal/middleware"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Check is one dependency the API needs to serve requests.
type Check struct {
	Name string
	Fn   func(ctx context.Context) error
}

type HealthHandler struct {
	checks []Check
}

func NewHealthHandler(checks ...Check) *HealthHandler {
	return &HealthHandler{checks: checks}
}

// Check is liveness: the process is up and serving. It never touches a
// dependency, so an outage elsewhere doesn't get the process restarted.
func (h *HealthHandler) Check(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "ok",
		"service": "hashvault",
	})
}

// Ready is readiness: every dependency answers. Before, nothing reported a
// lost broker, so /health stayed ok while emails silently stopped (A21). The
// body names what failed; the reasons, which can contain internal addresses,
// go to the log only.
func (h *HealthHandler) Ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	failing := []string{}
	for _, check := range h.checks {
		if err := check.Fn(ctx); err != nil {
			failing = append(failing, check.Name)
			middleware.Logger(c).Warn("readiness check failed", zap.String("check", check.Name), zap.Error(err))
		}
	}
	if len(failing) > 0 {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable", "failing": failing})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ready"})
}
