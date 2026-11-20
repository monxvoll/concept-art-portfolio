package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// MaxBodySize limits the size of incoming HTTP request bodies to maxBytes.
// Requests whose declared Content-Length exceeds maxBytes are rejected
// immediately with 413 Payload Too Large. For requests without a trusted
// Content-Length (such as chunked transfers), the body is wrapped in
// http.MaxBytesReader so downstream reads stop at maxBytes and fail with
// *http.MaxBytesError.
func MaxBodySize(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.ContentLength > maxBytes {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return
		}
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(unwrapResponseWriter(c.Writer), c.Request.Body, maxBytes)
		}
		c.Next()
	}
}

// unwrapResponseWriter peels gin.ResponseWriter (or any wrapper implementing
// Unwrap) so http.MaxBytesReader can call requestTooLarge on the underlying
// net/http response writer and close oversized connections without draining.
func unwrapResponseWriter(w http.ResponseWriter) http.ResponseWriter {
	for w != nil {
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			break
		}
		next := u.Unwrap()
		if next == nil {
			break
		}
		w = next
	}
	return w
}
