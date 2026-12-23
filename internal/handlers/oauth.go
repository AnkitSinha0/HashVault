package handlers

import (
	"crypto/subtle"
	"net/http"

	"github.com/AnkitSinha0/HashVault/internal/services"
	"github.com/gin-gonic/gin"
)

const (
	oauthStateCookie     = "hv_oauth_state"
	oauthStateCookiePath = "/api/v1/auth/google"
	oauthStateMaxAge     = 10 * 60 // seconds, same as the state's TTL in Redis
)

type OAuthHandler struct {
	oauth services.OAuthService
	// secureCookies marks the state cookie HTTPS-only. Off in development,
	// where the API is served over plain HTTP.
	secureCookies bool
}

func NewOAuthHandler(oauth services.OAuthService, secureCookies bool) *OAuthHandler {
	return &OAuthHandler{oauth: oauth, secureCookies: secureCookies}
}

// setStateCookie ties the OAuth state to this browser. Without it, an attacker
// can start a login, stop before the callback, and get a victim to open the
// callback URL: the victim ends up signed in to the attacker's account and
// uploads files there. SameSite must be Lax, not Strict: the callback is a
// navigation coming from Google, and Strict would withhold the cookie.
func (h *OAuthHandler) setStateCookie(c *gin.Context, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{ // #nosec G124 -- Secure is on in every env but development (main.go), which serves plain HTTP; oauth_test.go covers it
		Name:     oauthStateCookie,
		Value:    value,
		Path:     oauthStateCookiePath,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

// GoogleRedirect godoc
// GET /api/v1/auth/google
// Returns the Google consent URL. Client opens it in the browser.
func (h *OAuthHandler) GoogleRedirect(c *gin.Context) {
	url, state, err := h.oauth.GoogleAuthURL(c.Request.Context())
	if err != nil {
		respondError(c, http.StatusInternalServerError, "could not generate auth URL")
		return
	}
	h.setStateCookie(c, state, oauthStateMaxAge)
	c.JSON(http.StatusOK, gin.H{"url": url, "state": state})
}

// GoogleCallback godoc
// GET /api/v1/auth/google/callback
// Google redirects here after the user consents. Returns HashVault JWT pair.
func (h *OAuthHandler) GoogleCallback(c *gin.Context) {
	code := c.Query("code")
	state := c.Query("state")

	if code == "" || state == "" {
		respondError(c, http.StatusBadRequest, "missing code or state")
		return
	}

	cookie, err := c.Cookie(oauthStateCookie)
	if err != nil || subtle.ConstantTimeCompare([]byte(cookie), []byte(state)) != 1 {
		respondError(c, http.StatusUnauthorized, "login was not started in this browser")
		return
	}
	h.setStateCookie(c, "", -1) // single use

	resp, err := h.oauth.GoogleCallback(c.Request.Context(), code, state)
	if err != nil {
		respondServiceError(c, err)
		return
	}

	respondOK(c, resp)
}
