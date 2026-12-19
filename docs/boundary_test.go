package docs_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"reflect"
	"testing"

	"github.com/tedla-brandsema/serrors"
)

type probe struct{ calls int }

func (*probe) Error() string          { return "probe" }
func (p *probe) LogValue() slog.Value { p.calls++; return slog.StringValue("detail") }

func TestEvaluationTime(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
	cause := new(probe)
	err := serrors.Wrap("read", cause)
	logger.Debug("ignored", slog.Any("error", err))
	if cause.calls != 0 {
		t.Fatal("disabled record resolved the direct error")
	}
	logger.Debug("ignored", slog.Any("error", serrors.Value(err)))
	if cause.calls != 1 {
		t.Fatalf("explicit Value called the cause %d times, want one", cause.calls)
	}
}

func TestRenderedKeys(t *testing.T) {
	err := serrors.Wrap("load", serrors.Wrap("read", errors.New("missing")))
	err.Fields = []slog.Attr{
		slog.String("op", "old"), slog.String("field_op", "taken"),
		slog.String("op", "new"), slog.String("cause.op", "caller"),
	}
	want := []slog.Attr{
		slog.String("field_op2", "new"), slog.String("field_op", "taken"),
		slog.String("cause.op", "caller"), slog.String("op", "load"),
		slog.String("cause.op", "read"), slog.String("cause.cause", "missing"),
	}
	if got := serrors.Attrs(err); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if err.Fields[0].Key != "op" {
		t.Fatal("rendering changed the input")
	}
}

func TestWrappingVerb(t *testing.T) {
	inner := serrors.Wrap("findUser", sql.ErrNoRows, slog.Int("user_id", 42))
	for _, tc := range []struct {
		verb    string
		wrapped bool
	}{{"%w", true}, {"%v", false}} {
		t.Run(tc.verb, func(t *testing.T) {
			middle := fmt.Errorf("profile store: "+tc.verb, inner)
			err := serrors.Wrap("getUserProfile", middle)
			if errors.Is(err, sql.ErrNoRows) != tc.wrapped {
				t.Fatal("unexpected sentinel match")
			}
			fields := serrors.Attrs(err)
			if tc.wrapped {
				if len(fields) != 5 || !fields[1].Equal(slog.String("cause.via", "profile store")) || !fields[2].Equal(slog.Int("cause.user_id", 42)) {
					t.Fatalf("lost structured context: %v", fields)
				}
			} else if len(fields) != 2 || !fields[1].Equal(slog.String("cause", middle.Error())) {
				t.Fatalf("expected a string cause: %v", fields)
			}
		})
	}
}

func TestNamedFailures(t *testing.T) {
	writeCause := errors.New("write rejected")
	rollbackCause := errors.New("connection lost")
	writeErr := serrors.Wrap("save", writeCause)
	rollbackErr := serrors.Wrap("undo", rollbackCause)
	var out bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&out, nil))
	logger.Error("save failed",
		slog.Any("write", serrors.Value(writeErr)),
		slog.Any("rollback", serrors.Value(rollbackErr)))
	var record struct {
		Write, Rollback struct{ Op, Cause string }
	}
	if err := json.Unmarshal(out.Bytes(), &record); err != nil {
		t.Fatal(err)
	}
	if record.Write.Op != "save" || record.Rollback.Op != "undo" || record.Write.Cause != writeCause.Error() || record.Rollback.Cause != rollbackCause.Error() {
		t.Fatalf("unexpected roles: %s", out.String())
	}
	joined := errors.Join(writeErr, rollbackErr)
	if !errors.Is(joined, writeCause) || !errors.Is(joined, rollbackCause) {
		t.Fatal("join lost a cause")
	}
	want := []slog.Attr{slog.String("0.op", "save"), slog.String("0.cause", writeCause.Error()), slog.String("1.op", "undo"), slog.String("1.cause", rollbackCause.Error())}
	if got := serrors.Attrs(joined); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
