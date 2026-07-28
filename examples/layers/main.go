// Command layers shows the case the package exists for: context that is known
// deep in the call stack reaching a log record at the boundary without being
// formatted into a sentence on the way.
//
// The user_id is known in the repository. The decision to log is taken in the
// HTTP handler, three layers up. Nothing in between turns it into text, so the
// handler emits it as a field that a log pipeline can index and search.
//
// The middle layer wraps with fmt.Errorf, because real chains are not built
// with one library. That layer is opaque to serrors, and it used to collapse
// everything beneath it into a string. It no longer does: the descent continues
// past it, and the text it added is kept under "via".
package main

import (
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/tedla-brandsema/serrors"
)

// findUser is the repository. It knows which user was asked for, and that is
// the only place in the program that knows it.
func findUser(id int) error {
	// Pretend this came back from db.QueryRow(...).Scan(...).
	return serrors.Wrap("findUser", sql.ErrNoRows, slog.Int("user_id", id))
}

// loadProfile is a layer that predates serrors, or belongs to someone else.
// It wraps with fmt.Errorf, which is what most Go code does.
func loadProfile(id int) error {
	if err := findUser(id); err != nil {
		return fmt.Errorf("profile store: %w", err)
	}
	return nil
}

// getUserProfile is the service layer. It adds what it knows, which is which
// component this is, and nothing about the user.
func getUserProfile(id int) error {
	if err := loadProfile(id); err != nil {
		return serrors.Wrap("getUserProfile", err, slog.String("component", "user-service"))
	}
	return nil
}

// run is the HTTP handler: the boundary, and the only place that logs.
func run(w io.Writer) {
	logger := slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{} // drop the timestamp so the output is stable
			}
			return a
		},
	}))

	if err := getUserProfile(42); err != nil {
		// serrors.Value renders any error, whatever its outermost layer is.
		// Passing err straight to slog.Any works only while the top of the
		// chain is a *StructuredError, which is not something a handler can
		// rely on.
		logger.Error("request failed",
			slog.String("method", "GET"),
			slog.String("path", "/users/42"),
			slog.Any("error", serrors.Value(err)),
		)
	}
}

func main() {
	run(os.Stdout)
}
