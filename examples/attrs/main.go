// Command attrs shows the accumulated context going somewhere that is not a
// log record.
//
// serrors.Attrs returns the log record's error group flattened, with keys
// joined along the path by ".". Three consumers here are fed from one call: the
// log record, a tracing span, and the JSON body sent back to the client. None
// of them reconstructs anything, because the context never stopped being data.
//
// The dotted paths are already the shape a span wants. Span attributes are a
// flat set of typed key/value pairs, and every tracing convention resolves
// nesting the same way, with a separator in the key.
package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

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

// lastSegment returns the final element of a dotted path, so an "op" at any
// depth can be told from a caller field that merely ends in those letters.
func lastSegment(key string) string {
	if i := strings.LastIndex(key, "."); i >= 0 {
		return key[i+1:]
	}
	return key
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

	// One call, three consumers.
	attrs := serrors.Attrs(err)

	logger.Error("request failed", slog.Any("error", serrors.Value(err)))

	sp := &span{name: "GET /users/42"}
	sp.SetAttributes(attrs...)
	fmt.Fprintf(w, "span %s\n", sp.name)
	for _, a := range sp.attrs {
		fmt.Fprintf(w, "  %s=%v\n", a.Key, a.Value)
	}

	// The client is told which operations were involved, and nothing else.
	//
	// This is an allowlist, and outbound to a client it has to be. A blocklist
	// that dropped the keys we happen not to want today would ship every field
	// added anywhere in the stack tomorrow, to whoever is on the other end of
	// this response. Naming what may leave is the only version of this that
	// stays correct as the program grows.
	body := errorResponse{
		Message: "could not load profile",
		Details: map[string]string{},
	}
	for _, a := range attrs {
		if lastSegment(a.Key) != serrors.Operation.String() {
			continue
		}
		body.Details[a.Key] = a.Value.String()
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
