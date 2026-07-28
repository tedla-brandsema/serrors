// Command controlflow shows that adding structure costs nothing the standard
// library already gave you.
//
// The same error is used three ways in one handler: errors.Is decides whether
// the failure is worth retrying, errors.As pulls out the *StructuredError so
// its operation can be mapped to a status code, and the log record carries the
// fields. That is what separates this from attaching a map to an error. A
// bespoke error type that does not wrap gives up errors.Is and errors.As, and
// those are the two things Go code actually branches on.
package main

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"

	"github.com/tedla-brandsema/serrors"
)

// errTransient marks a condition worth retrying, as a driver's own retryable
// error would.
var errTransient = errors.New("database unavailable")

// findUser fails transiently the first time and definitively the second.
func findUser(id, attempt int) error {
	cause := error(sql.ErrNoRows)
	if attempt == 1 {
		cause = errTransient
	}
	return serrors.Wrap("findUser", cause,
		slog.Int("user_id", id),
		slog.Int("attempt", attempt),
	)
}

// statusFor maps the failing operation to a status code. errors.As reaches the
// outermost *StructuredError in the chain, whatever is wrapped around it.
func statusFor(err error) int {
	var se *serrors.StructuredError
	if !errors.As(err, &se) {
		return http.StatusInternalServerError
	}
	switch se.Op {
	case "findUser":
		return http.StatusNotFound
	case "authorize":
		return http.StatusForbidden
	default:
		return http.StatusInternalServerError
	}
}

func run(w io.Writer) {
	logger := slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{} // drop the timestamp so the output is stable
			}
			return a
		},
	}))

	var err error
	for attempt := 1; attempt <= 2; attempt++ {
		err = findUser(42, attempt)
		if err == nil {
			break
		}
		// errors.Is still sees through the wrapping to the sentinel.
		if !errors.Is(err, errTransient) {
			break
		}
		logger.Warn("retrying", slog.Any("error", serrors.Value(err)))
	}

	if err != nil {
		status := statusFor(err)
		logger.Error("request failed",
			slog.Int("status", status),
			slog.Any("error", serrors.Value(err)),
		)
		fmt.Fprintf(w, "HTTP %d %s\n", status, http.StatusText(status))
	}
}

func main() {
	run(os.Stdout)
}
