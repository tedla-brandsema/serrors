// Command attrs sends one error to a log, an internal span and a client.
// The span receives the flattened attributes. The response exposes only
// operation names explicitly approved for this endpoint.
package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/tedla-brandsema/serrors"
)

// span stands in for a tracing span. A real one has this shape: a name and a
// bag of key/value pairs. Attributes are kept in order so the output is stable.
type span struct {
	name  string
	attrs []slog.Attr
}

func (s *span) SetAttributes(attrs ...slog.Attr) {
	s.attrs = append(s.attrs, attrs...)
}

// errorResponse is the body sent back to the caller.
type errorResponse struct {
	Message string            `json:"message"`
	Details map[string]string `json:"details"`
}

func getUserProfile(id int) error {
	inner := serrors.Wrap("findUser", sql.ErrNoRows, slog.Int("user_id", id))
	return serrors.Wrap("getUserProfile", inner, slog.String("component", "user-service"))
}

// A dotted path alone cannot prove where a field came from. Only publish
// known path/value pairs, even if a caller field mimics an operation.
func publicDetails(attrs []slog.Attr) map[string]string {
	allowed := map[string]string{"op": "getUserProfile", "cause.op": "findUser"}
	details := make(map[string]string)
	for _, a := range attrs {
		if name, ok := allowed[a.Key]; ok && a.Value.Equal(slog.StringValue(name)) {
			details[a.Key] = name
		}
	}
	return details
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

	err := getUserProfile(42)

	// The log and the span render the same error independently.
	attrs := serrors.Attrs(err)

	logger.Error("request failed", slog.Any("error", serrors.Value(err)))

	sp := &span{name: "GET /users/42"}
	sp.SetAttributes(attrs...)
	fmt.Fprintf(w, "span %s\n", sp.name)
	for _, a := range sp.attrs {
		fmt.Fprintf(w, "  %s=%v\n", a.Key, a.Value)
	}

	body := errorResponse{
		Message: "could not load profile",
		Details: publicDetails(attrs),
	}
	// Not named err: that is the error this example is inspecting, and
	// shadowing it here would be an easy habit to copy out of this file.
	encoded, marshalErr := json.Marshal(body)
	if marshalErr != nil {
		panic(marshalErr)
	}
	fmt.Fprintf(w, "response %s\n", encoded)
}

func main() {
	run(os.Stdout)
}
