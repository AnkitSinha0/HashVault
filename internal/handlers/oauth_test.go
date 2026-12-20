package handlers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AnkitSinha0/HashVault/internal/dto"
	"github.com/AnkitSinha0/HashVault/internal/services"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type stubOAuth struct{ callbacks int }

func (s *stubOAuth) GoogleAuthURL(context.Context) (string, string, error) {
	return "https://accounts.google.com/x", "state-1", nil
}

func (s *stubOAuth) GoogleCallback(context.Context, string, string) (*dto.AuthResponse, error) {
	s.callbacks++
	return &dto.AuthResponse{}, nil
}

func oauthRouter(secure bool) (*gin.Engine, *stubOAuth) {
	gin.SetMode(gin.TestMode)
	stub := &stubOAuth{}
	h := NewOAuthHandler(stub, secure)
	r := gin.New()
	r.GET("/api/v1/auth/google", h.GoogleRedirect)
	r.GET("/api/v1/auth/google/callback", h.GoogleCallback)
	return r, stub
}

func get(r http.Handler, url string, cookies ...*http.Cookie) *http.Response {
	req := httptest.NewRequest(http.MethodGet, url, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Result()
}

func TestGoogleRedirect_SetsStateCookie(t *testing.T) {
	for _, secure := range []bool{true, false} {
		r, _ := oauthRouter(secure)
		cookies := get(r, "/api/v1/auth/google").Cookies()
		require.Len(t, cookies, 1)
		c := cookies[0]
		require.Equal(t, "state-1", c.Value)
		require.True(t, c.HttpOnly)
		require.Equal(t, secure, c.Secure)
		require.Equal(t, http.SameSiteLaxMode, c.SameSite)
		require.Equal(t, "/api/v1/auth/google", c.Path)
	}
}

// A13: a state that is valid in Redis but was issued to another browser.
func TestGoogleCallback_RequiresTheBrowserThatStartedIt(t *testing.T) {
	r, stub := oauthRouter(false)
	const url = "/api/v1/auth/google/callback?code=c&state=state-1"

	require.Equal(t, http.StatusUnauthorized, get(r, url).StatusCode)
	require.Equal(t, http.StatusUnauthorized, get(r, url, &http.Cookie{Name: oauthStateCookie, Value: "other"}).StatusCode)
	require.Zero(t, stub.callbacks, "a rejected callback must not reach the service")

	resp := get(r, url, &http.Cookie{Name: oauthStateCookie, Value: "state-1"})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, 1, stub.callbacks)
	require.Len(t, resp.Cookies(), 1)
	require.Negative(t, resp.Cookies()[0].MaxAge, "the cookie is cleared after use")
}

// A27: a body cut off by MaxBytesReader is a 413, not a confusing 400.
func TestBindJSON_TooLargeIs413(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"`+strings.Repeat("a", 100)+`"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Body = http.MaxBytesReader(w, c.Request.Body, 10)
	var req dto.CreateFolderRequest
	require.False(t, bindJSON(c, &req))
	require.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
}

func TestRespondServiceError_HidesTheCauseOfAnOutage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	respondServiceError(c, fmt.Errorf("%w: dial tcp 10.0.0.5:6379", services.ErrUnavailable))
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	require.NotContains(t, w.Body.String(), "10.0.0.5")
}
