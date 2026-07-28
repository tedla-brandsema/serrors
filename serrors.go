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
	Message

	numErrAttrs // sentinel: keep last, and keep errAttrStrings in step
)

var errAttrStrings = [numErrAttrs]string{
	Cause:     "cause",
	Operation: "op",
	Via:       "via",
	Message:   "msg",
}

var _ fmt.Stringer = ErrAttr(0)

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

// maxChainDepth bounds the traversal of an error chain. A chain can be cyclic,
// and the standard library will follow one until it exhausts the stack; a
// logging call is a bad place to find that out. The figure matches slog's own
// maxLogValues, and no chain a program builds on purpose comes close to it.
//
// It counts budget rather than layers, and a StructuredError layer costs two,
// so the depth actually reached is about half this. See KNOWN.md.
const maxChainDepth = 100

// truncated is what a traversal emits in place of the layers it did not reach.
// It is prefixed with the package name because it is the one string in a record
// that no caller wrote. It quotes no figure: the record and Attrs spend the
// budget at different rates, so there is no one count to state.
const truncated = "serrors: chain truncated"

// StructuredError is an error that carries the operation that failed, a
// message describing it, an optional cause, and structured context as slog
// attributes. Every one of those reaches the log record. Use [New] or [Wrap]
// to build one.
type StructuredError struct {
	Msg    string
	Op     string
	Err    error
	Fields []slog.Attr
}

// StructuredError is assembled entirely from interfaces the standard
// library already defines. Nothing here is new except the combination.
//
// Only two of the three have names. Wrapping is a method shape rather
// than an interface: errors.Unwrap, errors.Is and errors.As each assert
// on it inline, and the standard library never gave it a name to
// implement.
var (
	_ error                       = (*StructuredError)(nil)
	_ slog.LogValuer              = (*StructuredError)(nil)
	_ interface{ Unwrap() error } = (*StructuredError)(nil)
)

// Error joins the operation to whatever else the error carries, in the order
// [StructuredError.LogValue] emits them: "op: msg: cause" when there is both a
// message and a cause, "op: msg" for a leaf, "op: cause" for a wrapping error,
// and the operation alone when there is neither.
func (e *StructuredError) Error() string {
	switch {
	case e.Msg != "" && e.Err != nil:
		return fmt.Sprintf("%s: %s: %v", e.Op, e.Msg, e.Err)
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

// LogValue renders the error as a group: the caller's fields, the op, the
// message if there is one, and the cause.
//
// The cause is rendered as structure, not as a string. A cause that wraps
// opaquely, as [fmt.Errorf] with %w does, is descended through until a layer
// that can be rendered structurally is reached, so an unrecognised wrapper
// between two structured errors no longer collapses everything beneath it. The
// text such a wrapper contributes is not lost either: it is recorded under
// "via", and several stacked wrappers are joined outermost first into one
// value. Errors joined by [errors.Join] are nested as a group keyed by index.
//
// The keys the package emits itself ("op", "msg", "cause" and "via") always
// win, but a colliding caller attribute is never dropped: it is re-keyed to
// "field_"+key, and if that is taken as well an incrementing suffix is appended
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

	if e.Msg != "" {
		attrs = append(attrs, slog.String(Message.String(), e.Msg))
	}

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
// noise, not context. The caller skips an empty contribution.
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

// Attrs returns the error group of the log record, flattened.
//
// It is the record, not an approximation of it: the value [Value] would log is
// walked, and every leaf becomes one attribute whose key is the path to it,
// joined with ".". So an error two layers deep yields cause.op and
// cause.user_id, and the branches of a joined error are distinguished by their
// index, as in cause.0.op and cause.1.op. Values are resolved on the way, so a
// caller field holding a [slog.LogValuer] flattens the way the record renders
// it. Order follows the record: within a layer, the caller's fields as they
// were given, then the op, then the message, then the cause.
//
// This is the same flattening slog's own TextHandler applies to nested groups,
// and it is what makes a lateral branch representable at all: without a path,
// two joined siblings carrying the same field key are indistinguishable.
//
// The per-level collision policy of [StructuredError.LogValue] still applies
// within each layer. Nothing is renamed across layers, because the path already
// distinguishes them. That is not a guarantee of unique keys: a foreign
// [slog.LogValuer] whose group already holds a key this package also emits will
// produce it twice, at the same path. See KNOWN.md.
//
// A key a caller chose that itself contains a "." will read as though it were
// a path. Nothing here prevents that; keys are the caller's to choose.
//
// Nor is anything done about "msg", which a leaf error emits and which is also
// slog's own key for the record's message. Spreading these attributes at the
// top level of a record rather than under a key of their own will collide with
// it. That is the same hazard as a caller field named "time" or "level", which
// this package has never been in a position to prevent.
//
// The traversal is the record's, so it inherits the record's bound rather than
// applying one of its own, and a cyclic chain returns what the record carried
// rather than growing the slice forever. It gives out one layer sooner than the
// record on the deepest chains; see KNOWN.md.
func Attrs(err error) []slog.Attr {
	v := Value(err)
	if v.Kind() != slog.KindGroup {
		return nil
	}

	var out []slog.Attr
	var walk func(path string, v slog.Value)
	walk = func(path string, v slog.Value) {
		// Resolve before testing the kind: a caller's field may hold a
		// LogValuer, and the record would have resolved it.
		v = v.Resolve()
		if v.Kind() != slog.KindGroup {
			out = append(out, slog.Attr{Key: path, Value: v})
			return
		}
		for _, a := range v.Group() {
			key := a.Key
			if path != "" {
				key = path + "." + a.Key
			}
			walk(key, a.Value)
		}
	}
	walk("", v)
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
