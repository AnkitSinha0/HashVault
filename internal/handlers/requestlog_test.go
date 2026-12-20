package handlers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AnkitSinha0/HashVault/internal/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func loggedRouter() (*gin.Engine, *observer.ObservedLogs) {
	gin.SetMode(gin.TestMode)
	core, logs := observer.New(zap.DebugLevel)
	r := gin.New()
	r.Use(middleware.RequestLog(zap.New(core)))
	r.GET("/boom", func(c *gin.Context) { respondServiceError(c, errors.New("pq: connection refused to 10.0.0.9")) })
	r.GET("/ok", func(c *gin.Context) { respondOK(c, "fine") })
	return r, logs
}

// A26: a 500 shows the client nothing, so its cause must reach the log,
// findable by the request ID the client was given.
func TestUnhandledError_IsLoggedWithTheRequestID(t *testing.T) {
	r, logs := loggedRouter()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/boom", nil))

	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.NotContains(t, w.Body.String(), "10.0.0.9")
	id := w.Header().Get(middleware.RequestIDHeader)
	require.Len(t, id, 16)

	errs := logs.FilterMessage("unhandled error").All()
	require.Len(t, errs, 1)
	fields := errs[0].ContextMap()
	require.Equal(t, "pq: connection refused to 10.0.0.9", fields["error"])
	require.Equal(t, id, fields["request_id"])
	require.Equal(t, "/boom", fields["route"])
}

func TestRequestLog_OneLinePerRequestWithoutTheQuery(t *testing.T) {
	r, logs := loggedRouter()
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ok?code=SECRET-OAUTH-CODE&state=s", nil))

	lines := logs.FilterMessage("request").All()
	require.Len(t, lines, 1)
	fields := lines[0].ContextMap()
	require.Equal(t, "/ok", fields["path"])
	require.EqualValues(t, http.StatusOK, fields["status"])
	for _, e := range logs.All() {
		for _, v := range e.ContextMap() {
			s, _ := v.(string)
			require.NotContains(t, s, "SECRET-OAUTH-CODE")
		}
	}
}

func TestRequestLog_KeepsOnlyPlainIncomingIDs(t *testing.T) {
	r, _ := loggedRouter()
	for incoming, kept := range map[string]bool{
		"trace-abc_123.4":       true,
		"bad id\nwith newline":  false,
		strings.Repeat("a", 65): false,
		"":                      false,
	} {
		req := httptest.NewRequest(http.MethodGet, "/ok", nil)
		req.Header.Set(middleware.RequestIDHeader, incoming)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		got := w.Header().Get(middleware.RequestIDHeader)
		require.Equal(t, kept, got == incoming, "incoming %q, got %q", incoming, got)
		require.NotEmpty(t, got)
	}
}
