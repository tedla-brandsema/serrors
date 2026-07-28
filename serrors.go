package serrors

import (
	"fmt"
	"log/slog"
)

type ErrAttr int

const (
	Cause ErrAttr = iota
	Operation

	numErrAttrs // sentinel: keep last, and keep errAttrStrings in step
)

var errAttrStrings = [numErrAttrs]string{
	Cause:     "cause",
	Operation: "op",
}

func (e ErrAttr) String() string {
	if e < 0 || int(e) >= len(errAttrStrings) {
		return fmt.Sprintf("unknown ErrAttr(%d)", int(e))
	}
	return errAttrStrings[e]
}

// reservedKeys is the set of attribute keys the package emits itself. It is
// derived from errAttrStrings so the reserved set has one definition.
var reservedKeys = func() map[string]bool {
	m := make(map[string]bool, len(errAttrStrings))
	for _, s := range errAttrStrings {
		m[s] = true
	}
	return m
}()

// fieldPrefix is prepended to a caller attribute whose key is reserved.
const fieldPrefix = "field_"

// StructuredError represents a structured, optionally correlated error.
type StructuredError struct {
	Msg    string
	Op     string
	Err    error
	Fields []slog.Attr
}

func (e *StructuredError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Op, e.Err)
	}
	return e.Msg
}

func (e *StructuredError) Unwrap() error {
	return e.Err
}

// fields applies the collision policy to the caller-supplied attributes.
//
// The keys the package emits itself ("op", "cause") always win, but a
// colliding caller attribute is never dropped: it is re-keyed to "field_"+key,
// and if that is taken as well an incrementing suffix is appended
// ("field_op2", "field_op3", ...).
//
// Two caller attributes with the same key do not both appear: the last value
// wins, at the position of the first.
func (e *StructuredError) fields() []slog.Attr {
	out := make([]slog.Attr, 0, len(e.Fields))
	at := make(map[string]int, len(e.Fields))
	for _, a := range e.Fields {
		if i, ok := at[a.Key]; ok {
			out[i] = a
			continue
		}
		at[a.Key] = len(out)
		out = append(out, a)
	}

	for i, a := range out {
		if !reservedKeys[a.Key] {
			continue
		}
		key := fieldPrefix + a.Key
		for n := 2; ; n++ {
			if _, taken := at[key]; !taken {
				break
			}
			key = fmt.Sprintf("%s%s%d", fieldPrefix, a.Key, n)
		}
		delete(at, a.Key)
		at[key] = i
		out[i].Key = key
	}
	return out
}

func (e *StructuredError) LogValue() slog.Value {
	attrs := e.fields()
	attrs = append(attrs, slog.String(Operation.String(), e.Op))

	if e.Err != nil {
		// A cause that is itself a LogValuer is attached as a value, not a
		// string: the handler resolves it into a nested group, so the fields of
		// every layer survive. slog resolves nested LogValuers inside a
		// GroupValue for us, so there is no recursion to do here.
		if _, ok := e.Err.(slog.LogValuer); ok {
			attrs = append(attrs, slog.Any(Cause.String(), e.Err))
		} else {
			attrs = append(attrs, slog.String(Cause.String(), e.Err.Error()))
		}
	}

	return slog.GroupValue(attrs...)
}

// New creates a StructuredError with optional span correlation.
func New(op, msg string, err error, fields ...slog.Attr) error {
	return &StructuredError{
		Msg:    msg,
		Op:     op,
		Err:    err,
		Fields: fields,
	}
}
