package serrors

import (
	"fmt"
	"log/slog"
	"strconv"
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

// StructuredError is an error that carries the operation that failed, an
// optional cause, and structured context as slog attributes. Use [New] or
// [Wrap] to build one.
type StructuredError struct {
	Msg    string
	Op     string
	Err    error
	Fields []slog.Attr
}

// Error returns "op: msg" for a leaf error and "op: cause" for a wrapping one.
// If there is neither a message nor a cause it returns the operation alone.
func (e *StructuredError) Error() string {
	switch {
	case e.Err != nil:
		return fmt.Sprintf("%s: %v", e.Op, e.Err)
	case e.Msg != "":
		return fmt.Sprintf("%s: %s", e.Op, e.Msg)
	default:
		return e.Op
	}
}

func (e *StructuredError) Unwrap() error {
	return e.Err
}

// fields applies the collision policy described on [StructuredError.LogValue]
// to the caller-supplied attributes.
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

// LogValue renders the error as a group: the caller's fields, the op, and the
// cause. A cause that is itself a [slog.LogValuer] is nested rather than
// stringified, so the fields of every layer of the chain survive; errors joined
// by [errors.Join] are nested as a group keyed by index.
//
// The keys the package emits itself ("op" and "cause") always win, but a
// colliding caller attribute is never dropped: it is re-keyed to "field_"+key,
// and if that is taken as well an incrementing suffix is appended
// ("field_op2", "field_op3", ...). Two caller attributes with the same key do
// not both appear: the last value wins, at the position of the first.
func (e *StructuredError) LogValue() slog.Value {
	attrs := e.fields()
	attrs = append(attrs, slog.String(Operation.String(), e.Op))

	if e.Err != nil {
		attrs = append(attrs, slog.Attr{Key: Cause.String(), Value: causeValue(e.Err)})
	}

	return slog.GroupValue(attrs...)
}

// causeValue renders err as a log value. A LogValuer becomes a nested group, so
// the fields of every layer survive instead of collapsing into one string. An
// error joining several others becomes a group keyed by index. Anything else
// falls back to its message.
//
// Children are resolved here rather than handed to slog.Any: slog resolves a
// LogValuer held in an Attr, but not one sitting inside a slice.
func causeValue(err error) slog.Value {
	switch e := err.(type) {
	case slog.LogValuer:
		return e.LogValue()
	case interface{ Unwrap() []error }:
		errs := e.Unwrap()
		attrs := make([]slog.Attr, len(errs))
		for i, c := range errs {
			attrs[i] = slog.Attr{Key: strconv.Itoa(i), Value: causeValue(c)}
		}
		return slog.GroupValue(attrs...)
	default:
		return slog.StringValue(err.Error())
	}
}

// Attrs returns the structured context accumulated along an error chain.
//
// Layers are visited outermost first and depth first, the order errors.Is and
// errors.As use, including through errors joined by errors.Join. Each
// *StructuredError contributes its fields, in the order they were given,
// followed by its op. Other errors contribute nothing.
//
// The collision policy of LogValue applies across the whole slice, so no key
// appears twice: a caller attribute whose key is reserved is re-keyed with a
// "field_" prefix, two caller attributes with the same key collapse to the last
// value, and the op of each layer after the first is suffixed "op2", "op3" and
// so on.
func Attrs(err error) []slog.Attr {
	var raw []slog.Attr

	var walk func(error)
	walk = func(err error) {
		for err != nil {
			if se, ok := err.(*StructuredError); ok {
				raw = append(raw, se.fields()...)
				raw = append(raw, slog.String(Operation.String(), se.Op))
			}
			switch u := err.(type) {
			case interface{ Unwrap() error }:
				err = u.Unwrap()
			case interface{ Unwrap() []error }:
				for _, c := range u.Unwrap() {
					walk(c)
				}
				return
			default:
				return
			}
		}
	}
	walk(err)

	out := make([]slog.Attr, 0, len(raw))
	at := make(map[string]int, len(raw))
	for _, a := range raw {
		if i, ok := at[a.Key]; ok {
			if !reservedKeys[a.Key] {
				out[i] = a // caller versus caller: last one wins
				continue
			}
			base := a.Key
			for n := 2; ; n++ { // one op per layer, so keep them all
				a.Key = fmt.Sprintf("%s%d", base, n)
				if _, taken := at[a.Key]; !taken {
					break
				}
			}
		}
		at[a.Key] = len(out)
		out = append(out, a)
	}
	return out
}

// New returns a leaf error for the operation op, described by msg and carrying
// fields as structured context. The result is never nil.
func New(op, msg string, fields ...slog.Attr) *StructuredError {
	return &StructuredError{
		Msg:    msg,
		Op:     op,
		Fields: fields,
	}
}

// Wrap returns an error for the operation op with err as its cause, carrying
// fields as structured context. Logging the result records the fields of every
// layer of the chain, not just the outermost. The result is never nil.
//
// Wrapping a nil err is a programming error. Rather than panic on the failure
// path, Wrap degrades into a leaf error with no message, so the record still
// names the operation that reported a failure it did not have.
func Wrap(op string, err error, fields ...slog.Attr) *StructuredError {
	return &StructuredError{
		Op:     op,
		Err:    err,
		Fields: fields,
	}
}
