package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func ready(checks ...Check) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/ready", NewHealthHandler(checks...).Ready)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ready", nil))
	return w
}

// A21: a dependency that is down makes the API not ready, and says which one
// without leaking why.
func TestReady_ReportsFailingDependencies(t *testing.T) {
	ok := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("dial tcp 10.0.0.7:5672: refused") }

	w := ready(Check{"postgres", ok}, Check{"rabbitmq", ok})
	require.Equal(t, http.StatusOK, w.Code)

	w = ready(Check{"postgres", ok}, Check{"rabbitmq", down})
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	require.JSONEq(t, `{"status":"unavailable","failing":["rabbitmq"]}`, w.Body.String())
}
