package handlers

import (
	"errors"
	"net/http"

	"github.com/AnkitSinha0/HashVault/internal/middleware"
	"github.com/AnkitSinha0/HashVault/internal/repositories"
	"github.com/AnkitSinha0/HashVault/internal/services"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func respondOK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"data": data})
}

func respondCreated(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, gin.H{"data": data})
}

func respondError(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}

// bindJSON decodes and validates the body into req. On failure it writes the
// response and returns false: 413 when the body hit middleware.BodyLimit,
// 400 for anything else.
func bindJSON(c *gin.Context, req any) bool {
	err := c.ShouldBindJSON(req)
	if err == nil {
		return true
	}
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		respondError(c, http.StatusRequestEntityTooLarge, "request body too large")
		return false
	}
	respondError(c, http.StatusBadRequest, err.Error())
	return false
}

// respondServiceError maps well-known service/repo sentinel errors to HTTP
// status codes so every handler can call one function instead of a switch.
func respondServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrEmailTaken):
		respondError(c, http.StatusConflict, err.Error())
	case errors.Is(err, services.ErrPasswordTooLong):
		respondError(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrInvalidCredentials):
		respondError(c, http.StatusUnauthorized, err.Error())
	case errors.Is(err, services.ErrInvalidToken):
		respondError(c, http.StatusUnauthorized, err.Error())
	case errors.Is(err, services.ErrStorageExceeded):
		respondError(c, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, services.ErrUploadNotVerified):
		respondError(c, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, services.ErrInvalidCursor):
		respondError(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrInvalidChecksum):
		respondError(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrEmailNotVerified):
		respondError(c, http.StatusForbidden, services.ErrEmailNotVerified.Error())
	case errors.Is(err, services.ErrPasswordAccount):
		respondError(c, http.StatusConflict, services.ErrPasswordAccount.Error())
	case errors.Is(err, services.ErrUnavailable):
		// The wrapped cause names internal hosts, so only the sentinel goes out.
		respondError(c, http.StatusServiceUnavailable, services.ErrUnavailable.Error())
	case errors.Is(err, repositories.ErrNotFound):
		respondError(c, http.StatusNotFound, "not found")
	default:
		// The client gets nothing it could use against us, so the cause must go
		// to the log, or a 500 can never be explained (A26). The request ID in
		// the log line is also in the response's X-Request-ID header.
		middleware.Logger(c).Error("unhandled error",
			zap.Error(err),
			zap.String("method", c.Request.Method),
			zap.String("route", c.FullPath()),
		)
		respondError(c, http.StatusInternalServerError, "internal server error")
	}
}
