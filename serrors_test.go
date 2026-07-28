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
	"sort"
	"strings"
	"testing"
	"time"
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

	// Assert the properties that matter rather than the exact bytes. How
	// encoding/json renders a struct whose fields are unexported is the standard
	// library's business and may change; that the children arrive unresolved is
	// serrors' business and must not.
	value, ok := rawField(t, raw, "error")
	if !ok {
		t.Fatalf("no error value in record %s", raw)
	}
	if value[0] != '[' {
		t.Errorf("error is a JSON %c, want an array: %s", value[0], value)
	}

	// Had the children been resolved, these would be attributes of the record.
	// They are not: the encoder walked the structs instead, so the field the
	// child carried is nowhere to be found under its own name.
	rec := logMap(t, "boom", children)
	for _, key := range []string{"user_id", Operation.String(), Cause.String()} {
		if hasKey(rec, key) {
			t.Errorf("key %q is present, so the children were resolved: %s", key, raw)
		}
	}
}

// hasKey reports whether key occurs as an object key anywhere in a decoded
// record, at any depth.
func hasKey(v any, key string) bool {
	switch t := v.(type) {
	case map[string]any:
		for k, vv := range t {
			if k == key || hasKey(vv, key) {
				return true
			}
		}
	case []any:
		for _, vv := range t {
			if hasKey(vv, key) {
				return true
			}
		}
	}
	return false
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
		{ErrAttr(len(errAttrStrings)), "unknown ErrAttr(3)"}, // the boundary that used to panic
		{ErrAttr(9), "unknown ErrAttr(9)"},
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

// opaqueWrapper is an error that wraps without implementing anything serrors
// recognises, standing in for the wrapper types third-party libraries define.
type opaqueWrapper struct {
	msg string
	err error
}

func (o *opaqueWrapper) Error() string { return o.msg + ": " + o.err.Error() }
func (o *opaqueWrapper) Unwrap() error { return o.err }

// chainShapes covers every arrangement of layers the package has to render:
// structured errors adjacent, separated by an opaque wrapper, joined, and with
// the outermost layer not a StructuredError at all.
func chainShapes() []struct {
	name string
	err  error
} {
	leaf := func() *StructuredError {
		return Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42))
	}
	top := func(err error) *StructuredError {
		return Wrap("getUserProfile", err, slog.String("component", "user-service"))
	}
	return []struct {
		name string
		err  error
	}{
		{"Structured", top(leaf())},
		{"ThroughErrorf", top(fmt.Errorf("query layer: %w", leaf()))},
		{"ThroughJoin", top(errors.Join(leaf(), New("validate", "email is empty", slog.String("field", "email"))))},
		{"ThroughErrorfThenJoin", top(fmt.Errorf("query layer: %w", errors.Join(leaf(), ErrConnect)))},
		{"ThroughOpaqueType", top(&opaqueWrapper{msg: "repo", err: leaf()})},
		{"StructuredNotAtTop", fmt.Errorf("boundary: %w", top(leaf()))},
	}
}

// logTarget is what a caller hands to slog. A StructuredError goes in directly.
// Anything else has to go through the rendering serrors applies to a cause,
// because the package exports no entry point for an error it does not own.
func logTarget(err error) any {
	if se, ok := err.(*StructuredError); ok {
		return se
	}
	return causeValue(err, maxChainDepth)
}

func TestChainShapesRecord(t *testing.T) {
	for _, shape := range chainShapes() {
		t.Run(shape.name, func(t *testing.T) {
			t.Logf("record: %s", logJSON(t, "boom", logTarget(shape.err)))
			t.Logf(" Attrs: %v", Attrs(shape.err))
		})
	}
}

// recordLayers reduces a record to the multiset of key=value pairs describing
// the layers it found: every field, op and via, at every depth.
//
// Terminal messages are left out, because they are what an error at the bottom
// of a branch says rather than context a layer added, and Attrs reports nothing
// for an error that is not a StructuredError. Those are the string under
// "cause", and the string under the index of a joined branch that held no
// structure. A nested object under either key is a layer and is recursed into.
func recordLayers(t *testing.T, v any) []string {
	t.Helper()
	obj, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	var out []string
	for k, vv := range obj {
		if _, nested := vv.(map[string]any); nested {
			out = append(out, recordLayers(t, vv)...)
			continue
		}
		if k == Cause.String() || isIndexKey(k) {
			continue
		}
		out = append(out, fmt.Sprintf("%s=%v", k, vv))
	}
	sort.Strings(out)
	return out
}

// isIndexKey reports whether k is a joined error's positional key.
func isIndexKey(k string) bool {
	if k == "" {
		return false
	}
	return strings.TrimLeft(k, "0123456789") == ""
}

// attrLayers reduces Attrs output the same way, undoing the suffix that keeps
// one layer's reserved key from colliding with the next layer's.
func attrLayers(t *testing.T, attrs []slog.Attr) []string {
	t.Helper()
	out := make([]string, 0, len(attrs))
	for _, a := range attrs {
		key := strings.TrimRight(a.Key, "0123456789")
		if !reservedKeys[key] {
			key = a.Key
		}
		out = append(out, fmt.Sprintf("%s=%v", key, a.Value))
	}
	sort.Strings(out)
	return out
}

// TestChainShapesAgree is the acceptance criterion: whatever the shape of the
// chain, the record and Attrs must report the same layers. It is what stops the
// two accessors drifting apart again.
func TestChainShapesAgree(t *testing.T) {
	for _, shape := range chainShapes() {
		t.Run(shape.name, func(t *testing.T) {
			rec := logMap(t, "boom", logTarget(shape.err))
			fromRecord := recordLayers(t, rec["error"])
			fromAttrs := attrLayers(t, Attrs(shape.err))

			if !reflect.DeepEqual(fromRecord, fromAttrs) {
				t.Errorf("record and Attrs disagree\n record: %v\n  Attrs: %v", fromRecord, fromAttrs)
			}
			if len(fromRecord) == 0 {
				t.Error("no layers found at all; the comparison proves nothing")
			}
			t.Logf("layers: %v", fromRecord)
		})
	}
}

func TestAttrsThroughErrorf(t *testing.T) {
	inner := Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42))
	middle := fmt.Errorf("query layer: %w", inner)
	outer := Wrap("getUserProfile", middle, slog.String("component", "user-service"))

	got := Attrs(outer)
	want := []slog.Attr{
		slog.String("component", "user-service"),
		slog.String("op", "getUserProfile"),
		slog.String("via", "query layer"),
		slog.Int("user_id", 42),
		slog.String("op2", "readUserFromDB"),
	}
	if !attrsEqual(got, want) {
		t.Errorf("Attrs():\n got %v\nwant %v", got, want)
	}
}

func TestViaStackedWrappers(t *testing.T) {
	inner := Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42))
	outer := Wrap("getUserProfile", fmt.Errorf("repo: %w", fmt.Errorf("query layer: %w", inner)))

	raw := logJSON(t, "boom", outer)
	t.Logf("record: %s", raw)

	errObj := logMap(t, "boom", outer)["error"].(map[string]any)
	cause := errObj["cause"].(map[string]any)
	if got, want := cause["via"], "repo: query layer"; got != want {
		t.Errorf("via: got %#v, want %q", got, want)
	}
	for k, n := range keyCounts(t, raw, "error") {
		if n != 1 {
			t.Errorf("key %q occurs %d times, want 1", k, n)
		}
	}
}

func TestViaSuffixFormat(t *testing.T) {
	inner := Wrap("readUserFromDB", sql.ErrNoRows)
	outer := Wrap("getUserProfile", fmt.Errorf("%w: while loading the profile", inner))

	cause := logMap(t, "boom", outer)["error"].(map[string]any)["cause"].(map[string]any)
	if got, want := cause["via"], "while loading the profile"; got != want {
		t.Errorf("via: got %#v, want %q", got, want)
	}
}

// The two ways a wrapper's contribution can come to nothing are not the same,
// and are not treated the same.
func TestViaContribution(t *testing.T) {
	inner := Wrap("readUserFromDB", sql.ErrNoRows)

	tests := []struct {
		name string
		err  error
		want string // empty means no via key may appear at all
	}{
		// Removing the child's message leaves nothing, so the wrapper added
		// nothing of its own and there is no contribution to record.
		{"NoTextOfItsOwn", fmt.Errorf("%w", inner), ""},
		// The child's message is nowhere in the parent's, so there is nothing
		// to cut out and the whole message stays.
		{"ChildMessageAbsent", &rewritingWrapper{err: inner}, "rewritten"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			outer := Wrap("getUserProfile", test.err)
			rec := logMap(t, "boom", outer)
			t.Logf("record: %s", logJSON(t, "boom", outer))

			if test.want == "" {
				if hasKey(rec, Via.String()) {
					t.Errorf("a via key is present, want none: %v", rec)
				}
				if attrs := Attrs(outer); attrLayers(t, attrs) == nil {
					t.Error("Attrs returned nothing")
				} else if hasViaAttr(attrs) {
					t.Errorf("Attrs carries a via, want none: %v", attrs)
				}
				return
			}

			cause := rec["error"].(map[string]any)["cause"].(map[string]any)
			if got := cause[Via.String()]; got != test.want {
				t.Errorf("via: got %#v, want %q", got, test.want)
			}
		})
	}
}

func hasViaAttr(attrs []slog.Attr) bool {
	for _, a := range attrs {
		if strings.TrimRight(a.Key, "0123456789") == Via.String() {
			return true
		}
	}
	return false
}

type rewritingWrapper struct{ err error }

func (r *rewritingWrapper) Error() string { return "rewritten" }
func (r *rewritingWrapper) Unwrap() error { return r.err }

// An opaque wrapper with nothing structured below it contributes no via: the
// tail is just a message, and is rendered as the string it always was.
func TestNoViaWithoutStructureBelow(t *testing.T) {
	outer := Wrap("getUserProfile", fmt.Errorf("query layer: %w", sql.ErrNoRows))

	errObj := logMap(t, "boom", outer)["error"].(map[string]any)
	want := map[string]any{
		"op":    "getUserProfile",
		"cause": "query layer: sql: no rows in result set",
	}
	if !reflect.DeepEqual(errObj, want) {
		t.Errorf("error:\n got %#v\nwant %#v", errObj, want)
	}
	if got := Attrs(outer); len(got) != 1 || got[0].Key != "op" {
		t.Errorf("Attrs(): got %v, want just the op", got)
	}
}

func TestViaReservedKeyCollision(t *testing.T) {
	err := Wrap("getUserProfile", sql.ErrNoRows, slog.String("via", "caller-supplied"))

	raw := logJSON(t, "boom", err)
	t.Logf("record: %s", raw)

	errObj := logMap(t, "boom", err)["error"].(map[string]any)
	want := map[string]any{
		"field_via": "caller-supplied",
		"op":        "getUserProfile",
		"cause":     "sql: no rows in result set",
	}
	if !reflect.DeepEqual(errObj, want) {
		t.Errorf("error:\n got %#v\nwant %#v", errObj, want)
	}
}

// A cyclic chain used to exhaust the stack in LogValue and run forever in
// Attrs. Both must now terminate with the structure gathered before the limit.
// Neither may call Error(), which still recurses on a cycle.
func TestCyclicChainTerminates(t *testing.T) {
	cycle := func() *StructuredError {
		a := Wrap("a", nil, slog.Int("depth", 1))
		b := Wrap("b", a, slog.Int("depth", 2))
		a.Err = b
		return a
	}

	done := make(chan struct{})
	go func() {
		defer close(done)

		rec := logMap(t, "cycle", cycle())
		if !strings.Contains(fmt.Sprint(rec), truncated) {
			t.Errorf("record does not report truncation: %v", rec)
		}

		attrs := Attrs(cycle())
		if len(attrs) == 0 {
			t.Error("Attrs returned nothing")
		}
		if len(attrs) > 4*maxChainDepth {
			t.Errorf("Attrs returned %d attrs, want a bounded number", len(attrs))
		}
	}()

	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("cyclic chain did not terminate")
	}
}

func TestValueNil(t *testing.T) {
	v := Value(nil)
	if v.Kind() != slog.KindGroup {
		t.Fatalf("Value(nil) kind: got %v, want a group", v.Kind())
	}
	if n := len(v.Group()); n != 0 {
		t.Errorf("Value(nil) has %d attrs, want an empty group", n)
	}

	// An empty group is dropped by slog along with its key, so a nil error
	// contributes nothing to the record and leaves its siblings alone.
	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	})).Error("boom", slog.Any("error", Value(nil)), slog.String("keep", "me"))

	got := strings.TrimSpace(buf.String())
	want := `{"level":"ERROR","msg":"boom","keep":"me"}`
	if got != want {
		t.Errorf("record:\n got %s\nwant %s", got, want)
	}
}

// A chain whose outermost layer is not a StructuredError keeps its structure
// when it goes through Value, and loses all of it when it does not.
func TestValueAtTheBoundary(t *testing.T) {
	inner := Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42))
	err := fmt.Errorf("boundary: %w", inner)

	direct := logJSON(t, "request failed", err)
	t.Logf("without Value: %s", direct)
	if hasKey(logMap(t, "request failed", err), "user_id") {
		t.Error("user_id survived without Value; the premise of the test is stale")
	}

	through := logJSON(t, "request failed", Value(err))
	t.Logf("   with Value: %s", through)

	rec := logMap(t, "request failed", Value(err))
	want := map[string]any{
		"level": "ERROR",
		"msg":   "request failed",
		"error": map[string]any{
			"via":     "boundary",
			"user_id": float64(42),
			"op":      "readUserFromDB",
			"cause":   "sql: no rows in result set",
		},
	}
	if !reflect.DeepEqual(rec, want) {
		t.Errorf("record:\n got %#v\nwant %#v", rec, want)
	}
}

func TestValueOnStructuredError(t *testing.T) {
	err := Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42))

	if got, want := logJSON(t, "boom", Value(err)), logJSON(t, "boom", err); !bytes.Equal(got, want) {
		t.Errorf("Value changed the record for a StructuredError:\n got %s\nwant %s", got, want)
	}
}

// Value is what a caller reaches for when the error they hold is not one of
// ours, which at a request boundary is the common case.
func ExampleValue() {
	inner := Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42))
	err := fmt.Errorf("boundary: %w", inner)

	exampleLogger().Error("request failed", slog.Any("error", Value(err)))
	// Output:
	// {"level":"ERROR","msg":"request failed","error":{"via":"boundary","user_id":42,"op":"readUserFromDB","cause":"sql: no rows in result set"}}
}
