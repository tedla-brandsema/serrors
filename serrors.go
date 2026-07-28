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

func (e *StructuredError) LogValue() slog.Value {
	attrs := make([]slog.Attr, 0)
	attrs = append(attrs, e.Fields...)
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
