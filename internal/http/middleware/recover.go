package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/midavuha1/go-course-lab/internal/http/domainerror"
)

func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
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

				span := trace.SpanFromContext(r.Context())
				span.SetStatus(codes.Error, "Internal Server Error")

				logger.LogAttrs(
					r.Context(),
					slog.LevelError,
					"panic recovered",
					slog.Any("panic", rec),
					slog.String("stack", string(debug.Stack())),
				)

				domainerror.Respond(
					w,
					r,
					fmt.Errorf("panic: %v", rec),
				)
			}()

			next.ServeHTTP(w, r)
		})
	}
}
