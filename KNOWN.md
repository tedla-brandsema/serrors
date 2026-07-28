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

## A foreign LogValuer can produce a duplicate "via"

If such a value returns a group that already contains a `via` key, `withVia`
prepends a second one and the record carries the key twice. Only reachable
through a foreign LogValuer, which can emit duplicate keys by itself anyway,
so the collision policy does not reach it.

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

## The collision policy can be walked around

`StructuredError`'s fields are exported and mutable. A caller who assigns
`Fields` directly after construction, rather than passing attributes to `New`
or `Wrap`, gets whatever they assigned, reserved keys included.
