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

## The record and Attrs give up at different depths

`logValue` and the `Attrs` walk charge the traversal budget differently: each
`StructuredError` layer costs the record two units, the loop's own decrement
plus the one `logValue` passes down, and costs the walk one. The record
therefore gives up at roughly half the depth `Attrs` reaches.

Measured on a chain of `Wrap` calls over a `New` leaf: the record carries 51
layers intact and is truncated from 52, while `Attrs` returns layers up to 100
and stops. The exact boundary depends on the shape of the chain, so treat those
as the scale rather than as a contract.

Nobody builds a 50-layer chain, so the disagreement is unreachable in practice,
and making the two charge identically is more churn than the problem is worth.
The truncation string quotes no figure, for this reason.

## A foreign LogValuer that also wraps is read two ways

`causeValue` stops at any `slog.LogValuer` and lets it render itself, on the
grounds that it asked to. The `Attrs` walk does not recognise foreign
LogValuers and descends past them into whatever is below. For that one shape
the record and `Attrs` report different layers.

## A foreign LogValuer can produce a duplicate "via"

If such a value returns a group that already contains a `via` key, `withVia`
prepends a second one and the record carries the key twice. Only reachable
through a foreign LogValuer, which can emit duplicate keys by itself anyway,
so the collision policy does not reach it.

## The collision policy can be walked around

`StructuredError`'s fields are exported and mutable. A caller who assigns
`Fields` directly after construction, rather than passing attributes to `New`
or `Wrap`, gets whatever they assigned, reserved keys included.

## Attrs cannot represent lateral branches

`Attrs` returns a flat slice, so joined siblings have nowhere separate to go.
Two siblings carrying the same field key collapse under last wins, and the
value that survives ends up positioned next to the wrong `op`. A caller reading
the slice in order will attribute it to the wrong layer.

Under review. Whatever replaces it has to decide whether the flat slice stays
and gains disambiguation, or whether lateral branches need a shape of their own.
