package middleware

import (
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Logging records one structured log line per request.
func Logging(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return loggingWith(func(*http.Request) *slog.Logger { return logger })
}

// LoggingRoutes routes /v1/* access logs to gatewayLogger and all other paths to apiLogger.
func LoggingRoutes(apiLogger, gatewayLogger *slog.Logger) func(http.Handler) http.Handler {
	if apiLogger == nil {
		apiLogger = slog.Default()
	}
	if gatewayLogger == nil {
		gatewayLogger = apiLogger
	}
	return loggingWith(func(r *http.Request) *slog.Logger {
		if strings.HasPrefix(r.URL.Path, "/v1/") {
			return gatewayLogger
		}
		return apiLogger
	})
}

func loggingWith(selectLogger func(*http.Request) *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			recorder := &responseRecorder{ResponseWriter: w}
			completed := false
			defer func() {
				status := recorder.status
				if status == 0 {
					if completed {
						status = http.StatusOK
					} else {
						status = http.StatusInternalServerError
					}
				}
				selectLogger(r).InfoContext(r.Context(), "http request",
					"method", r.Method,
					"path", r.URL.Path,
					"status", status,
					"bytes", recorder.bytes,
					"duration_ms", time.Since(start).Milliseconds(),
				)
			}()
			next.ServeHTTP(recorder, r)
			completed = true
		})
	}
}

type responseRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *responseRecorder) WriteHeader(status int) {
	if r.status != 0 {
		return
	}
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *responseRecorder) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.WriteHeader(http.StatusOK)
	}
	n, err := r.ResponseWriter.Write(p)
	r.bytes += n
	return n, err
}

func (r *responseRecorder) Flush() {
	if r.status == 0 {
		r.WriteHeader(http.StatusOK)
	}
	if flusher, ok := r.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (r *responseRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
