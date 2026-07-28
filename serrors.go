package serrors

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
)

type ErrAttr int

const (
	Cause ErrAttr = iota
	Operation
	Via

	numErrAttrs // sentinel: keep last, and keep errAttrStrings in step
)

var errAttrStrings = [numErrAttrs]string{
	Cause:     "cause",
	Operation: "op",
	Via:       "via",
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

// maxChainDepth bounds how many layers of an error chain the package will
// traverse. An error chain can be cyclic, and the standard library will follow
// one until it exhausts the stack; a logging call is a bad place to find that
// out. The limit matches slog's own maxLogValues, and no chain a program builds
// on purpose comes close to it.
const maxChainDepth = 100

// truncated is what a traversal emits in place of the layers it did not reach.
// It is prefixed with the package name because it is the one string in a record
// that no caller wrote. It quotes no figure: the record and Attrs spend the
// budget at different rates, so there is no one count to state.
const truncated = "serrors: chain truncated"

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
// cause.
//
// The cause is rendered as structure, not as a string. A cause that wraps
// opaquely, as [fmt.Errorf] with %w does, is descended through until a layer
// that can be rendered structurally is reached, so an unrecognised wrapper
// between two structured errors no longer collapses everything beneath it. The
// text such a wrapper contributes is not lost either: it is recorded under
// "via", and several stacked wrappers are joined outermost first into one
// value. Errors joined by [errors.Join] are nested as a group keyed by index.
//
// The keys the package emits itself ("op", "cause" and "via") always win, but a
// colliding caller attribute is never dropped: it is re-keyed to "field_"+key,
// and if that is taken as well an incrementing suffix is appended
// ("field_op2", "field_op3", ...). Two caller attributes with the same key do
// not both appear: the last value wins, at the position of the first.
//
// The traversal is bounded, so a cyclic chain terminates with the structure
// gathered so far rather than running until the stack is exhausted. The layers
// left unread are reported in place of the cause.
func (e *StructuredError) LogValue() slog.Value {
	return e.logValue(maxChainDepth)
}

// logValue is LogValue with the remaining traversal budget threaded through.
// LogValue itself cannot carry it, since its signature belongs to slog.
func (e *StructuredError) logValue(depth int) slog.Value {
	attrs := e.fields()
	attrs = append(attrs, slog.String(Operation.String(), e.Op))

	if e.Err != nil {
		attrs = append(attrs, slog.Attr{Key: Cause.String(), Value: causeValue(e.Err, depth-1)})
	}

	return slog.GroupValue(attrs...)
}

// causeValue renders err as a log value, descending through wrappers it cannot
// render until it reaches one it can.
//
// A layer is renderable if it is a [slog.LogValuer] or joins several errors;
// anything else is opaque, and is passed through with its own contribution to
// the message collected for "via". If the chain runs out before a renderable
// layer is found, the whole tail is the message and is rendered as the string
// it always was.
//
// Children are resolved here rather than handed to slog.Any: slog resolves a
// LogValuer held in an Attr, but not one sitting inside a slice.
func causeValue(err error, depth int) slog.Value {
	if err == nil {
		return slog.GroupValue()
	}
	var via []string

	for cur := err; depth > 0; depth-- {
		switch e := cur.(type) {
		case *StructuredError:
			return withVia(via, e.logValue(depth-1))
		case slog.LogValuer:
			return withVia(via, e.LogValue())
		case interface{ Unwrap() []error }:
			children := e.Unwrap()
			attrs := make([]slog.Attr, len(children))
			for i, c := range children {
				attrs[i] = slog.Attr{Key: strconv.Itoa(i), Value: causeValue(c, depth-1)}
			}
			return withVia(via, slog.GroupValue(attrs...))
		}

		child := errors.Unwrap(cur)
		if child == nil {
			// Nothing structured anywhere below, so the text is all there is
			// and the whole tail belongs in one string, as before.
			return slog.StringValue(err.Error())
		}
		if text := contribution(cur, child); text != "" {
			via = append(via, text)
		}
		cur = child
	}
	return slog.StringValue(truncated)
}

// withVia prefixes v with the contributions of the opaque wrappers that were
// descended through to reach it.
func withVia(via []string, v slog.Value) slog.Value {
	if len(via) == 0 {
		return v
	}
	attr := slog.String(Via.String(), strings.Join(via, ": "))
	if v.Kind() == slog.KindGroup {
		return slog.GroupValue(append([]slog.Attr{attr}, v.Group()...)...)
	}
	return slog.GroupValue(attr, slog.Attr{Key: Cause.String(), Value: v})
}

// contribution returns the text parent adds over the message of its child,
// which is what a developer wrote at that layer and the only thing an opaque
// wrapper carries. fmt.Errorf can put the verb anywhere in the format string,
// so the child's message is cut out wherever it sits and the separators around
// the hole are trimmed.
//
// The two ways that can come to nothing are not the same. If the child's
// message is not in the parent's at all, the parent rewrote it rather than
// added to it, and the whole message is kept, because text a caller wrote is
// never worth dropping. If the child's message is all the parent's message was,
// as with fmt.Errorf("%w", err), the wrapper added nothing of its own and the
// result is empty: repeating the tail beside the structure it duplicates is
// noise, not context. Callers skip an empty contribution.
func contribution(parent, child error) string {
	p, c := parent.Error(), child.Error()

	i := strings.Index(p, c)
	if i < 0 {
		return p
	}
	return strings.Trim(p[:i]+p[i+len(c):], " \t\r\n:,;-")
}

// Value renders any error as a log value, on the same terms as
// [StructuredError.LogValue]: layers are descended through until one that can
// be rendered structurally is reached, the text of opaque wrappers is kept
// under "via", joined errors are nested by index, and the traversal is bounded.
//
// Use it when the error being logged is not itself a *StructuredError. Handing
// such an error to slog directly loses everything the package accumulated: a
// [log/slog.JSONHandler] renders any value that implements error, and does not
// implement [encoding/json.Marshaler], as its Error() string, which is the flat
// message the structure existed to replace.
//
//	logger.Error("request failed", slog.Any("error", serrors.Value(err)))
//
// A nil error renders as an empty group, which slog drops from the record
// along with its key, so a nil error contributes nothing.
func Value(err error) slog.Value {
	return causeValue(err, maxChainDepth)
}

// Attrs returns the structured context accumulated along an error chain.
//
// Layers are visited outermost first and depth first, the order errors.Is and
// errors.As use, including through errors joined by errors.Join. Each
// *StructuredError contributes its fields, in the order they were given,
// followed by its op. A wrapper that is opaque to the package, such as one made
// by [fmt.Errorf] with %w, contributes the text it adds under "via", on the
// same terms as [StructuredError.LogValue]: stacked wrappers are joined into
// one value, and wrappers with no structured layer below them contribute
// nothing, because there are no layers left for them to introduce.
//
// The collision policy of LogValue applies across the whole slice, so no key
// appears twice: a caller attribute whose key is reserved is re-keyed with a
// "field_" prefix, two caller attributes with the same key collapse to the last
// value, and the op of each layer after the first is suffixed "op2", "op3" and
// so on.
//
// The traversal is bounded, so a cyclic chain returns what was gathered before
// the limit rather than growing the slice forever.
func Attrs(err error) []slog.Attr {
	var raw []slog.Attr

	var walk func(error, int)
	walk = func(err error, depth int) {
		var via []string

		// flush emits the wrappers descended through since the last layer. It
		// runs only when a layer is actually reached, so a trailing wrapper
		// with nothing structured below it is dropped, matching the record.
		flush := func() {
			if len(via) > 0 {
				raw = append(raw, slog.String(Via.String(), strings.Join(via, ": ")))
				via = nil
			}
		}

		for err != nil && depth > 0 {
			depth--
			if se, ok := err.(*StructuredError); ok {
				flush()
				raw = append(raw, se.fields()...)
				raw = append(raw, slog.String(Operation.String(), se.Op))
			}
			if u, ok := err.(interface{ Unwrap() []error }); ok {
				flush()
				for _, c := range u.Unwrap() {
					walk(c, depth)
				}
				return
			}
			child := errors.Unwrap(err)
			if child == nil {
				return
			}
			if _, ok := err.(*StructuredError); !ok {
				if text := contribution(err, child); text != "" {
					via = append(via, text)
				}
			}
			err = child
		}
	}
	walk(err, maxChainDepth)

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
