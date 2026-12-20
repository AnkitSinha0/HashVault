package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AnkitSinha0/HashVault/internal/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func clientIP(t *testing.T, trusted []string, remote, forwarded string) string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r, err := NewEngine(trusted, zap.NewNop())
	require.NoError(t, err)
	r.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })
	req := httptest.NewRequest(http.MethodGet, "/ip", nil)
	req.RemoteAddr = remote + ":5555"
	req.Header.Set("X-Forwarded-For", forwarded)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Body.String()
}

// A27: a client must not be able to choose its own IP with a header.
func TestNewEngine_IgnoresForwardedForByDefault(t *testing.T) {
	require.Equal(t, "203.0.113.7", clientIP(t, nil, "203.0.113.7", "1.2.3.4"))
}

func TestNewEngine_BelievesOnlyConfiguredProxies(t *testing.T) {
	require.Equal(t, "1.2.3.4", clientIP(t, []string{"10.0.0.0/8"}, "10.1.2.3", "1.2.3.4"))
	require.Equal(t, "203.0.113.7", clientIP(t, []string{"10.0.0.0/8"}, "203.0.113.7", "1.2.3.4"))
}

func TestNewEngine_RejectsBadProxyList(t *testing.T) {
	_, err := NewEngine([]string{"not-an-ip"}, zap.NewNop())
	require.Error(t, err)
}

// A27: bodies are capped, whether or not the client declares the length.
func TestNewEngine_CapsTheBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r, err := NewEngine(nil, zap.NewNop())
	require.NoError(t, err)
	var read int
	r.POST("/echo", func(c *gin.Context) {
		var v map[string]any
		if err := c.ShouldBindJSON(&v); err != nil {
			c.String(http.StatusBadRequest, err.Error())
			return
		}
		read++
		c.Status(http.StatusOK)
	})
	big := `{"x":"` + strings.Repeat("a", middleware.MaxBodyBytes) + `"}`

	declared := httptest.NewRequest(http.MethodPost, "/echo", strings.NewReader(big))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, declared)
	require.Equal(t, http.StatusRequestEntityTooLarge, w.Code)

	chunked := httptest.NewRequest(http.MethodPost, "/echo", strings.NewReader(big))
	chunked.ContentLength = -1 // length unknown, as with Transfer-Encoding: chunked
	w = httptest.NewRecorder()
	r.ServeHTTP(w, chunked)
	require.Contains(t, w.Body.String(), "request body too large")
	require.Zero(t, read)

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/echo", strings.NewReader(`{"x":"small"}`)))
	require.Equal(t, http.StatusOK, w.Code)
}
