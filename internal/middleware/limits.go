package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// MaxBodyBytes caps every request body. The API only ever receives small JSON
// metadata; file bytes go straight to the object store through presigned URLs.
const MaxBodyBytes = 1 << 20 // 1 MiB

// BodyLimit stops a client from making the server read an unbounded body into
// memory (A27). A declared Content-Length over the limit is refused at once;
// a chunked body is cut off by MaxBytesReader when it crosses the limit, and
// the JSON binding then fails with *http.MaxBytesError.
func BodyLimit(limit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.ContentLength > limit {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return
		}
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}
