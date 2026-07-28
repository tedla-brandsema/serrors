# Known limitations

Things this package does not do, decided rather than overlooked. None of them
has a fix in progress. They are here so the next person to open the repo finds
them written down instead of rediscovering them.

There is no v1 yet, so any of these is still open to being settled differently.

## Cycles through opaque wrappers still hang

`Error()` recurses without bound on a cyclic chain, and `contribution` has to
call `Error()` on both a wrapper and its child to work out what the wrapper
added. A cycle made purely of opaque wrappers therefore still runs until the
stack is exhausted, inside `Error()` rather than inside the traversal.

Cycles through `StructuredError` terminate: `LogValue` and `Attrs` are both
depth bounded, and neither calls `Error()` on a chain it has not proved finite.

## maxChainDepth is not the depth it bounds

`logValue` spends two units of the traversal budget per `StructuredError`
layer, the loop's own decrement plus the one it passes down, so a constant
named for 100 layers gives up at around half that. The name says one thing and
the behaviour is another.

`Attrs` is the record flattened, so it inherits the bound rather than applying
its own, and the two now truncate together. Not quite exactly: `Value` spends
one unit recognising the outermost layer before delegating, so `Attrs` starts a
unit poorer and gives out one layer sooner. Measured on a chain of `Wrap` calls
over a `New` leaf, the record carries 51 layers intact and `Attrs` 50, leaving a
single-layer window where the record is complete and `Attrs` is truncated. The
exact boundary depends on the shape of the chain, so treat those as the scale
rather than as a contract.

Nobody builds a 50-layer chain, so none of this is reachable in practice, and
making the paths charge identically is more churn than the problem is worth.
The truncation string quotes no figure, for this reason.

## A foreign LogValuer can produce a duplicate key

If such a value returns a group that already contains a key this package also
emits, `withVia` prepends its own and the key appears twice. Observed with a
value whose group holds `via`:

```json
{"op":"outer","cause":{"via":"wrapper text","via":"mine","x":"1"}}
```

`Attrs` reports the same duplication rather than resolving it, returning two
attributes with the identical key `cause.via`. The collision policy applies to
attributes a caller passes to `New` or `Wrap`, and a foreign LogValuer's group
is neither, so nothing reaches it. Such a value can emit duplicate keys among
its own attributes anyway.

## "msg" is also slog's key for the record message

A leaf error emits `msg`, and `slog.MessageKey` is `"msg"` as well. Nothing is
done about that. Spreading `Attrs` at the top level of a record, rather than
under a key of its own, collides with the record's own message. It is the same
hazard as a caller field named `time` or `level`, which the package has never
been in a position to prevent, and it is documented on `Attrs` for the same
reason.

## StructuredError cannot carry multiple causes

`StructuredError` implements `Unwrap() error` and deliberately not
`Unwrap() []error`. The two cannot coexist on one type: `errors.Is` and
`errors.As` reach the wrapped errors through a type switch whose singular case
comes first (`errors/wrap.go`, the `is` and `As` helpers), and a Go type switch
takes the first matching case, so a type carrying both methods has its plural
method ignored entirely.

Carrying several causes on the type itself would therefore mean giving up the
singular `Unwrap`, not adding to it. Multiple causes are handled by wrapping an
`errors.Join`, which keeps the two shapes on separate types, and any future
decision to do otherwise has to start from that trade.

## ErrAttr is exported and reaches nothing

`ErrAttr` and its four constants, `Cause`, `Operation`, `Via` and `Message`,
are exported, and no exported function takes one as a parameter or returns one.
The only thing a caller can do with them is call `String`, to name a key when
writing a log query without hardcoding the literal:

```go
query := serrors.Operation.String() + ":getUserProfile"
```

Whether that earns four exported constants and an exported type, or whether the
keys should simply be documented strings, is open. The type also carries a
`Message` constant sitting beside `slog.MessageKey`, which is a second reason to
look at it before v1.

## The collision policy can be walked around

`StructuredError`'s fields are exported and mutable. A caller who assigns
`Fields` directly after construction, rather than passing attributes to `New`
or `Wrap`, gets whatever they assigned, reserved keys included.
