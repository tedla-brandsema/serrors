package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/tedla-brandsema/serrors"
)

func TestRun(t *testing.T) {
	var buf bytes.Buffer
	run(&buf)

	const want = `{"level":"ERROR","msg":"request failed","error":{"component":"user-service","op":"getUserProfile","cause":{"user_id":42,"op":"findUser","cause":"sql: no rows in result set"}}}
span GET /users/42
  component=user-service
  op=getUserProfile
  cause.user_id=42
  cause.op=findUser
  cause.cause=sql: no rows in result set
response {"message":"could not load profile","details":{"cause.op":"findUser","op":"getUserProfile"}}
`
	if got := buf.String(); got != want {
		t.Errorf("output:\n got %s\nwant %s", got, want)
	}
}

// The response body is built from an allowlist, so what matters is the
// property, not the fixed string: only operations may leave, whatever fields
// the rest of the program starts carrying. Matching the exact output alone
// would still pass if the filter were inverted back into a blocklist and the
// example began teaching the opposite of examples/redaction.
func TestResponseCarriesOnlyOperations(t *testing.T) {
	var buf bytes.Buffer
	run(&buf)
	out := buf.String()

	_, encoded, found := strings.Cut(strings.TrimSpace(out), "response ")
	if !found {
		t.Fatalf("no response line in output:\n%s", out)
	}

	var body errorResponse
	if err := json.Unmarshal([]byte(encoded), &body); err != nil {
		t.Fatalf("unmarshal %s: %v", encoded, err)
	}
	want := map[string]string{"op": "getUserProfile", "cause.op": "findUser"}
	if !reflect.DeepEqual(body.Details, want) {
		t.Fatalf("public details: got %v, want %v", body.Details, want)
	}

	// The span is internal and gets everything, which is the contrast the
	// example is drawing. If it stops differing from the response, there is no
	// longer a point being made.
	if !strings.Contains(out, "cause.user_id=42") {
		t.Error("the span no longer carries the user_id")
	}
}

func TestResponseRejectsLookalikeFields(t *testing.T) {
	err := serrors.Wrap("getUserProfile", getUserProfile(42),
		slog.Group("internal", slog.String("op", "private")),
		slog.String("private.op", "private"),
		slog.String("cause.op", "unapproved"))
	got := publicDetails(serrors.Attrs(err))
	// The immediate cause is another getUserProfile, not the approved findUser.
	if !reflect.DeepEqual(got, map[string]string{"op": "getUserProfile"}) {
		t.Fatalf("unexpected public details: %v", got)
	}
}
