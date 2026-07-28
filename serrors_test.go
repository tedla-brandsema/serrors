package serrors

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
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

// hasKey reports whether key occurs anywhere in the decoded record.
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

// mustPanic runs f and returns the recovered value, failing if f did not panic.
func mustPanic(t *testing.T, f func()) (v any) {
	t.Helper()
	defer func() {
		if v = recover(); v == nil {
			t.Error("expected panic, got none")
		}
	}()
	f()
	return nil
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
			err: New("CreateUser",
				"could not create user",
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
				nil,
				slog.String("file", "config.yaml"),
			),
			wantRecord: map[string]any{
				"level": "ERROR",
				"msg":   "missing file",
				"error": map[string]any{
					"file": "config.yaml",
					"op":   "LoadConfig",
				},
			},
			wantMsg:    "missing file",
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

// TestCharacterisation_NestedCauseIsFlattened records current, defective
// behaviour that later work will change: a wrapped StructuredError is reduced
// to its Error() string, so every field below the outermost layer is lost.
func TestCharacterisation_NestedCauseIsFlattened(t *testing.T) {
	inner := New("readUserFromDB", "", sql.ErrNoRows, slog.Int("user_id", 42))
	outer := New("getUserProfile", "", inner, slog.String("component", "user-service"))

	raw := logJSON(t, outer.Error(), outer)
	t.Logf("record: %s", raw)

	rec := logMap(t, outer.Error(), outer)
	errObj, ok := rec["error"].(map[string]any)
	if !ok {
		t.Fatalf("error is not an object: %#v", rec["error"])
	}

	wantKeys := []string{"component", "op", "cause"}
	if len(errObj) != len(wantKeys) {
		t.Errorf("error keys: got %v, want exactly %v", keysOf(errObj), wantKeys)
	}
	for _, k := range wantKeys {
		if _, ok := errObj[k]; !ok {
			t.Errorf("missing key %q", k)
		}
	}

	if _, ok := errObj["cause"].(string); !ok {
		t.Errorf("cause: got %#v, want string", errObj["cause"])
	}

	if hasKey(rec, "user_id") {
		t.Error("user_id survived; the inner layer is no longer flattened")
	}
}

// TestCharacterisation_ReservedKeyCollision records current, defective
// behaviour that later work will change: a caller field whose key collides
// with a reserved key produces a JSON object with duplicate keys.
func TestCharacterisation_ReservedKeyCollision(t *testing.T) {
	err := New("getUserProfile", "", sql.ErrNoRows,
		slog.String("op", "caller-supplied"),
		slog.String("cause", "caller-supplied"),
	)

	raw := logJSON(t, err.Error(), err)
	t.Logf("record: %s", raw)

	counts := keyCounts(t, raw, "error")
	for _, k := range []string{"op", "cause"} {
		if counts[k] != 2 {
			t.Errorf("key %q: got %d occurrences, want 2", k, counts[k])
		}
	}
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

func keysOf(m map[string]any) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	return ks
}
