package routes

import (
	"fmt"

	"github.com/AnkitSinha0/HashVault/internal/handlers"
	"github.com/AnkitSinha0/HashVault/internal/middleware"
	appjwt "github.com/AnkitSinha0/HashVault/pkg/jwt"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type Handlers struct {
	Health  *handlers.HealthHandler
	Auth    *handlers.AuthHandler
	OAuth   *handlers.OAuthHandler
	Folders *handlers.FolderHandler
	Files   *handlers.FileHandler
}

// NewEngine builds the Gin engine with the cross-cutting protections every
// route gets. trustedProxies lists the addresses (IPs or CIDRs) of reverse
// proxies whose X-Forwarded-For is believed. Empty trusts none, so ClientIP()
// is the connection's own address and a client can't pick its IP (A27):
// rate limiting by IP (Phase 7) would be worthless otherwise. Gin's default
// is to trust every proxy.
//
// RequestLog comes first, so it also sees the 500 that Recovery writes after a
// panic.
func NewEngine(trustedProxies []string, log *zap.Logger) (*gin.Engine, error) {
	r := gin.New()
	r.Use(middleware.RequestLog(log), gin.Recovery(), middleware.BodyLimit(middleware.MaxBodyBytes))
	if len(trustedProxies) == 0 {
		trustedProxies = nil
	}
	if err := r.SetTrustedProxies(trustedProxies); err != nil {
		return nil, fmt.Errorf("server.trusted_proxies: %w", err)
	}
	return r, nil
}

func Setup(r *gin.Engine, h Handlers, jwt *appjwt.Manager) {
	r.GET("/health", h.Health.Check)
	r.GET("/ready", h.Health.Ready)

	v1 := r.Group("/api/v1")

	// Public auth routes — no JWT required.
	auth := v1.Group("/auth")
	{
		auth.POST("/register", h.Auth.Register)
		auth.POST("/login", h.Auth.Login)
		auth.POST("/refresh", h.Auth.Refresh)
		auth.POST("/logout", h.Auth.Logout)

		// OAuth2 — Google
		auth.GET("/google", h.OAuth.GoogleRedirect)
		auth.GET("/google/callback", h.OAuth.GoogleCallback)
	}

	// All protected routes live here — RequireAuth validates the Bearer token.
	protected := v1.Group("/", middleware.RequireAuth(jwt))

	folders := protected.Group("/folders")
	{
		folders.POST("", h.Folders.Create)
		folders.GET("", h.Folders.ListRoot)
		folders.GET("/:id", h.Folders.ListChildren)
		folders.PATCH("/:id", h.Folders.Rename)
		folders.DELETE("/:id", h.Folders.Delete)
	}

	files := protected.Group("/files")
	{
		files.GET("", h.Files.List)
		files.POST("/init-upload", h.Files.InitUpload)
		files.POST("/confirm", h.Files.Confirm)
		files.GET("/:id/download", h.Files.Download)
		files.DELETE("/:id", h.Files.Delete)
	}
}
