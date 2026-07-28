package serrors

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"reflect"
	"strings"
	"testing"
)

var ErrConnect = errors.New("failed to connect")

// logJSON logs v under the key "error" through a slog JSONHandler and returns
// the raw record bytes. The "time" attribute is dropped so records are
// byte-for-byte deterministic.
func logJSON(t *testing.T, msg string, v any) []byte {
	t.Helper()
	var buf bytes.Buffer
	h := slog.NewJSONHandler(&buf, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	})
	slog.New(h).Error(msg, slog.Any("error", v))
	return bytes.TrimSpace(buf.Bytes())
}

// logMap is logJSON decoded into a map.
func logMap(t *testing.T, msg string, v any) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(logJSON(t, msg, v), &m); err != nil {
		t.Fatalf("unmarshal record: %v", err)
	}
	return m
}

// keyCounts returns how often each key occurs in the JSON object stored under
// topKey. It walks tokens rather than decoding into a map, so duplicate keys
// are visible.
func keyCounts(t *testing.T, raw []byte, topKey string) map[string]int {
	t.Helper()
	obj, ok := rawField(t, raw, topKey)
	if !ok {
		t.Fatalf("no %q object in record %s", topKey, raw)
	}
	counts := map[string]int{}
	dec := json.NewDecoder(bytes.NewReader(obj))
	if _, err := dec.Token(); err != nil { // opening brace
		t.Fatalf("token: %v", err)
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatalf("token: %v", err)
		}
		counts[tok.(string)]++
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return counts
}

// rawField returns the undecoded JSON value of a top-level key.
func rawField(t *testing.T, raw []byte, key string) ([]byte, bool) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	if _, err := dec.Token(); err != nil {
		t.Fatalf("token: %v", err)
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatalf("token: %v", err)
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if tok.(string) == key {
			return v, true
		}
	}
	return nil, false
}

func TestStructuredError(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantRecord map[string]any
		wantMsg    string
		wantUnwrap error
	}{
		{
			name: "WithFieldsAndCause",
			err: Wrap("CreateUser",
				ErrConnect,
				slog.Int("user_id", 1234),
				slog.Bool("retry", true),
			),
			wantRecord: map[string]any{
				"level": "ERROR",
				"msg":   "CreateUser: failed to connect",
				"error": map[string]any{
					"user_id": float64(1234),
					"retry":   true,
					"op":      "CreateUser",
					"cause":   "failed to connect",
				},
			},
			wantMsg:    "CreateUser: failed to connect",
			wantUnwrap: ErrConnect,
		},
		{
			name: "WithoutCause",
			err: New("LoadConfig",
				"missing file",
				slog.String("file", "config.yaml"),
			),
			wantRecord: map[string]any{
				"level": "ERROR",
				"msg":   "LoadConfig: missing file",
				"error": map[string]any{
					"file": "config.yaml",
					"op":   "LoadConfig",
				},
			},
			wantMsg:    "LoadConfig: missing file",
			wantUnwrap: nil,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var se *StructuredError
			if !errors.As(test.err, &se) {
				t.Fatal("expected error to be StructuredError")
			}

			if got := se.Error(); got != test.wantMsg {
				t.Errorf("Error(): got %q, want %q", got, test.wantMsg)
			}

			if test.wantUnwrap != nil && !errors.Is(test.err, test.wantUnwrap) {
				t.Errorf("Unwrap(): expected to match %q", test.wantUnwrap)
			}

			got := logMap(t, se.Error(), se)
			if !reflect.DeepEqual(got, test.wantRecord) {
				t.Errorf("record:\n got %#v\nwant %#v", got, test.wantRecord)
			}
		})
	}
}

func TestWrapNil(t *testing.T) {
	err := Wrap("saveOrder", nil, slog.Int("order_id", 7))

	if err == nil {
		t.Fatal("Wrap returned nil")
	}
	if got, want := err.Error(), "saveOrder"; got != want {
		t.Errorf("Error(): got %q, want %q", got, want)
	}
	if got := errors.Unwrap(err); got != nil {
		t.Errorf("Unwrap(): got %v, want nil", got)
	}

	errObj := logMap(t, err.Error(), err)["error"].(map[string]any)
	want := map[string]any{"order_id": float64(7), "op": "saveOrder"}
	if !reflect.DeepEqual(errObj, want) {
		t.Errorf("error:\n got %#v\nwant %#v", errObj, want)
	}
}

func TestNestedCause(t *testing.T) {
	inner := Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42))
	outer := Wrap("getUserProfile", inner, slog.String("component", "user-service"))

	t.Logf("record: %s", logJSON(t, outer.Error(), outer))

	rec := logMap(t, outer.Error(), outer)
	want := map[string]any{
		"level": "ERROR",
		"msg":   "getUserProfile: readUserFromDB: sql: no rows in result set",
		"error": map[string]any{
			"component": "user-service",
			"op":        "getUserProfile",
			"cause": map[string]any{
				"user_id": float64(42),
				"op":      "readUserFromDB",
				"cause":   "sql: no rows in result set",
			},
		},
	}
	if !reflect.DeepEqual(rec, want) {
		t.Errorf("record:\n got %#v\nwant %#v", rec, want)
	}
}

func TestNestedCauseThreeLayers(t *testing.T) {
	l3 := Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42))
	l2 := Wrap("loadProfile", l3, slog.String("cache", "miss"))
	l1 := Wrap("handleRequest", l2, slog.String("component", "user-service"))

	t.Logf("record: %s", logJSON(t, l1.Error(), l1))

	rec := logMap(t, l1.Error(), l1)
	want := map[string]any{
		"level": "ERROR",
		"msg":   "handleRequest: loadProfile: readUserFromDB: sql: no rows in result set",
		"error": map[string]any{
			"component": "user-service",
			"op":        "handleRequest",
			"cause": map[string]any{
				"cache": "miss",
				"op":    "loadProfile",
				"cause": map[string]any{
					"user_id": float64(42),
					"op":      "readUserFromDB",
					"cause":   "sql: no rows in result set",
				},
			},
		},
	}
	if !reflect.DeepEqual(rec, want) {
		t.Errorf("record:\n got %#v\nwant %#v", rec, want)
	}
}

func TestPlainCauseRendersAsString(t *testing.T) {
	err := Wrap("CreateUser", ErrConnect, slog.Int("attempt", 3))

	rec := logMap(t, err.Error(), err)
	errObj := rec["error"].(map[string]any)
	if got, want := errObj["cause"], "failed to connect"; got != want {
		t.Errorf("cause: got %#v, want %q", got, want)
	}
}

type countingValuer struct{ n *int }

func (c countingValuer) LogValue() slog.Value {
	*c.n++
	return slog.StringValue("expensive")
}

// TestLogValueNotCalledBelowLevel documents that accumulating context is free
// on the suppressed path: a record below the handler's level never resolves
// its LogValuers.
func TestLogValueNotCalledBelowLevel(t *testing.T) {
	var calls int
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelError}))

	logger.Debug("suppressed", slog.Any("error", countingValuer{&calls}))

	if calls != 0 {
		t.Errorf("LogValue called %d times, want 0", calls)
	}
	if buf.Len() != 0 {
		t.Errorf("handler wrote %q, want nothing", buf.String())
	}
}

func TestReservedKeyCollision(t *testing.T) {
	err := Wrap("getUserProfile", sql.ErrNoRows,
		slog.String("op", "caller-supplied"),
		slog.String("cause", "caller-supplied"),
	)

	raw := logJSON(t, err.Error(), err)
	t.Logf("record: %s", raw)

	rec := logMap(t, err.Error(), err)
	want := map[string]any{
		"level": "ERROR",
		"msg":   "getUserProfile: sql: no rows in result set",
		"error": map[string]any{
			"field_op":    "caller-supplied",
			"field_cause": "caller-supplied",
			"op":          "getUserProfile",
			"cause":       "sql: no rows in result set",
		},
	}
	if !reflect.DeepEqual(rec, want) {
		t.Errorf("record:\n got %#v\nwant %#v", rec, want)
	}

	for k, n := range keyCounts(t, raw, "error") {
		if n != 1 {
			t.Errorf("key %q occurs %d times, want 1", k, n)
		}
	}
}

func TestReservedKeyCollisionPrefixTaken(t *testing.T) {
	err := Wrap("getUserProfile", sql.ErrNoRows,
		slog.String("op", "caller-supplied"),
		slog.String("field_op", "also-caller-supplied"),
	)

	raw := logJSON(t, err.Error(), err)
	t.Logf("record: %s", raw)

	errObj := logMap(t, err.Error(), err)["error"].(map[string]any)
	want := map[string]any{
		"field_op2": "caller-supplied",
		"field_op":  "also-caller-supplied",
		"op":        "getUserProfile",
		"cause":     "sql: no rows in result set",
	}
	if !reflect.DeepEqual(errObj, want) {
		t.Errorf("error:\n got %#v\nwant %#v", errObj, want)
	}
}

func TestCallerDuplicateKeyLastWins(t *testing.T) {
	err := Wrap("getUserProfile", sql.ErrNoRows,
		slog.Int("attempt", 1),
		slog.String("region", "eu-west-1"),
		slog.Int("attempt", 3),
	)

	raw := logJSON(t, err.Error(), err)
	t.Logf("record: %s", raw)

	errObj := logMap(t, err.Error(), err)["error"].(map[string]any)
	want := map[string]any{
		"attempt": float64(3),
		"region":  "eu-west-1",
		"op":      "getUserProfile",
		"cause":   "sql: no rows in result set",
	}
	if !reflect.DeepEqual(errObj, want) {
		t.Errorf("error:\n got %#v\nwant %#v", errObj, want)
	}

	for k, n := range keyCounts(t, raw, "error") {
		if n != 1 {
			t.Errorf("key %q occurs %d times, want 1", k, n)
		}
	}
}

func TestJoinedCause(t *testing.T) {
	joined := errors.Join(
		Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42)),
		ErrConnect,
		New("validate", "email is empty", slog.String("field", "email")),
	)
	err := Wrap("getUserProfile", joined, slog.String("component", "user-service"))

	t.Logf("record: %s", logJSON(t, "getUserProfile failed", err))

	rec := logMap(t, "getUserProfile failed", err)
	want := map[string]any{
		"level": "ERROR",
		"msg":   "getUserProfile failed",
		"error": map[string]any{
			"component": "user-service",
			"op":        "getUserProfile",
			"cause": map[string]any{
				"0": map[string]any{
					"user_id": float64(42),
					"op":      "readUserFromDB",
					"cause":   "sql: no rows in result set",
				},
				"1": "failed to connect",
				"2": map[string]any{
					"field": "email",
					"op":    "validate",
				},
			},
		},
	}
	if !reflect.DeepEqual(rec, want) {
		t.Errorf("record:\n got %#v\nwant %#v", rec, want)
	}
}

// TestJoinedCauseTheWrongWay is here to document the trap the implementation
// avoids: slog resolves a LogValuer held in an Attr, but not one sitting inside
// a []any handed to slog.Any. The encoder then reaches the raw structs. This is
// what serrors must never emit.
func TestJoinedCauseTheWrongWay(t *testing.T) {
	children := []any{
		Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42)),
		ErrConnect,
	}

	raw := logJSON(t, "boom", children)
	t.Logf("record: %s", raw)

	const want = `{"level":"ERROR","msg":"boom","error":[{"Msg":"","Op":"readUserFromDB","Err":{},"Fields":[{"Key":"user_id","Value":{}}]},{}]}`
	if string(raw) != want {
		t.Errorf("record:\n got %s\nwant %s", raw, want)
	}
}

func TestAttrs(t *testing.T) {
	inner := Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42))
	outer := Wrap("getUserProfile", inner, slog.String("component", "user-service"))

	got := Attrs(outer)
	want := []slog.Attr{
		slog.String("component", "user-service"),
		slog.String("op", "getUserProfile"),
		slog.Int("user_id", 42),
		slog.String("op2", "readUserFromDB"),
	}
	if !attrsEqual(got, want) {
		t.Errorf("Attrs():\n got %v\nwant %v", got, want)
	}
}

func TestAttrsCollisions(t *testing.T) {
	inner := Wrap("readUserFromDB", sql.ErrNoRows,
		slog.String("op", "caller-supplied"),
		slog.Int("attempt", 3),
	)
	outer := Wrap("getUserProfile", inner, slog.Int("attempt", 1))

	got := Attrs(outer)
	want := []slog.Attr{
		slog.Int("attempt", 3), // caller versus caller: last one wins
		slog.String("op", "getUserProfile"),
		slog.String("field_op", "caller-supplied"),
		slog.String("op2", "readUserFromDB"),
	}
	if !attrsEqual(got, want) {
		t.Errorf("Attrs():\n got %v\nwant %v", got, want)
	}
}

func TestAttrsJoined(t *testing.T) {
	joined := errors.Join(
		Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42)),
		New("validate", "email is empty", slog.String("field", "email")),
	)
	outer := Wrap("getUserProfile", joined, slog.String("component", "user-service"))

	got := Attrs(outer)
	want := []slog.Attr{
		slog.String("component", "user-service"),
		slog.String("op", "getUserProfile"),
		slog.Int("user_id", 42),
		slog.String("op2", "readUserFromDB"),
		slog.String("field", "email"),
		slog.String("op3", "validate"),
	}
	if !attrsEqual(got, want) {
		t.Errorf("Attrs():\n got %v\nwant %v", got, want)
	}
}

func TestAttrsNil(t *testing.T) {
	if got := Attrs(nil); len(got) != 0 {
		t.Errorf("Attrs(nil): got %v, want empty", got)
	}
	if got := Attrs(ErrConnect); len(got) != 0 {
		t.Errorf("Attrs(plain): got %v, want empty", got)
	}
}

func attrsEqual(a, b []slog.Attr) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !a[i].Equal(b[i]) {
			return false
		}
	}
	return true
}

func TestErrAttrOutOfRange(t *testing.T) {
	tests := []struct {
		in   ErrAttr
		want string
	}{
		{ErrAttr(len(errAttrStrings)), "unknown ErrAttr(2)"}, // the boundary that used to panic
		{ErrAttr(2), "unknown ErrAttr(2)"},
		{ErrAttr(-1), "unknown ErrAttr(-1)"},
	}
	for _, test := range tests {
		if got := test.in.String(); got != test.want {
			t.Errorf("ErrAttr(%d).String(): got %q, want %q", int(test.in), got, test.want)
		}
	}
}

// TestErrAttrStringsComplete fails if an ErrAttr constant is added without a
// matching entry in errAttrStrings.
func TestErrAttrStringsComplete(t *testing.T) {
	if int(numErrAttrs) != len(errAttrStrings) {
		t.Fatalf("%d ErrAttr constants, %d strings", int(numErrAttrs), len(errAttrStrings))
	}
	for a := ErrAttr(0); a < numErrAttrs; a++ {
		s := a.String()
		if s == "" || strings.HasPrefix(s, "unknown") {
			t.Errorf("ErrAttr(%d).String() = %q", int(a), s)
		}
	}
}

func exampleLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	}))
}

func ExampleNew() {
	err := New("loadConfig", "missing file", slog.String("path", "/etc/app.yaml"))

	fmt.Println(err)
	exampleLogger().Error("startup failed", slog.Any("error", err))
	// Output:
	// loadConfig: missing file
	// {"level":"ERROR","msg":"startup failed","error":{"path":"/etc/app.yaml","op":"loadConfig"}}
}

func ExampleWrap() {
	err := Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42))

	fmt.Println(err)
	fmt.Println(errors.Is(err, sql.ErrNoRows))
	exampleLogger().Error("query failed", slog.Any("error", err))
	// Output:
	// readUserFromDB: sql: no rows in result set
	// true
	// {"level":"ERROR","msg":"query failed","error":{"user_id":42,"op":"readUserFromDB","cause":"sql: no rows in result set"}}
}

// Wrapping twice keeps the fields of both layers: the inner error is nested
// under "cause" rather than flattened into a string.
func ExampleWrap_nested() {
	inner := Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42))
	err := Wrap("getUserProfile", inner, slog.String("component", "user-service"))

	exampleLogger().Error("request failed", slog.Any("error", err))
	// Output:
	// {"level":"ERROR","msg":"request failed","error":{"component":"user-service","op":"getUserProfile","cause":{"user_id":42,"op":"readUserFromDB","cause":"sql: no rows in result set"}}}
}

func ExampleAttrs() {
	inner := Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42))
	err := Wrap("getUserProfile", inner, slog.String("component", "user-service"))

	for _, a := range Attrs(err) {
		fmt.Printf("%s=%v\n", a.Key, a.Value)
	}
	// Output:
	// component=user-service
	// op=getUserProfile
	// user_id=42
	// op2=readUserFromDB
}
