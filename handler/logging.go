package handler

import (
	"log"
	"net/http"
	"time"
)

// statusRecorder wraps http.ResponseWriter to capture the HTTP status code.
// Go's default ResponseWriter doesn't expose the status code after WriteHeader is called,
// so we "wrap" it with our own struct that records it.
//
// This technique is called "embedding" — by putting http.ResponseWriter inside the struct
// without a field name, statusRecorder automatically gets all of ResponseWriter's methods.
// We only override WriteHeader to add our recording logic.
type statusRecorder struct {
	http.ResponseWriter        // Embedded interface — gives us Write(), Header(), etc. for free
	statusCode          int    // Stores the status code that was written
}

// WriteHeader overrides the embedded ResponseWriter's WriteHeader.
// It saves the status code and then calls the original WriteHeader.
func (r *statusRecorder) WriteHeader(code int) {
	r.statusCode = code
	r.ResponseWriter.WriteHeader(code) // Call the original — don't forget this!
}

// LoggingMiddleware logs each request with method, path, status, and duration.
//
// Middleware in Go follows the pattern: func(next http.Handler) http.Handler
// It wraps a handler, does something before/after, then calls next.ServeHTTP().
// Think of it like layers of an onion — each middleware wraps the next handler.
//
// Example log output: "GET /ping 200 145µs"
func LoggingMiddleware(next http.Handler) http.Handler {
	// http.HandlerFunc is an adapter that lets a plain function be used as http.Handler.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now() // Record when the request started

		// Wrap the ResponseWriter so we can capture the status code
		recorder := &statusRecorder{ResponseWriter: w, statusCode: http.StatusOK}

		// Call the actual handler (the "next" in the middleware chain)
		next.ServeHTTP(recorder, r)

		// After the handler returns, log the request details
		log.Printf("%s %s %d %s",
			r.Method,                                // GET, POST, etc.
			r.URL.Path,                              // /ping, /api/resource, etc.
			recorder.statusCode,                     // 200, 429, 500, etc.
			time.Since(start).Round(time.Microsecond), // How long the request took
		)
	})
}
