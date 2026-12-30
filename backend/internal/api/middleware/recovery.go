package middleware

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"

	"rotator/backend/internal/api/jsonapi"
)

// Recovery catches panics and returns a JSON:API internal error response.
func Recovery(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				rec := recover()
				if rec == nil {
					return
				}
				if rec == http.ErrAbortHandler {
					panic(rec)
				}
				logger.ErrorContext(r.Context(), "panic recovered",
					"panic", rec,
					"method", r.Method,
					"path", r.URL.Path,
					"stack", string(debug.Stack()),
				)
				w.Header().Set("Content-Type", jsonapi.MediaType)
				w.WriteHeader(http.StatusInternalServerError)
				_ = json.NewEncoder(w).Encode(jsonapi.ErrorDocument(jsonapi.ErrorObject{
					Status: strconv.Itoa(http.StatusInternalServerError),
					Code:   "internal_error",
					Title:  http.StatusText(http.StatusInternalServerError),
					Detail: "internal server error",
				}))
			}()
			next.ServeHTTP(w, r)
		})
	}
}
