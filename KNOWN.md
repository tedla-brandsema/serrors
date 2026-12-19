# Known limitations

Things this package does not do, decided rather than overlooked. None of them
has a fix in progress. They are here so the next person to open the repo finds
them written down instead of rediscovering them.

There is no v1 yet, so any of these is still open to being settled differently.

## Cycles through opaque wrappers still hang

Keep the error graph acyclic. When only structured layers refer back to
one another, `LogValue` and `Attrs` can truncate their traversal. Calling
`Error()` directly on that same cycle can still exhaust the stack.

An opaque wrapper changes the situation. To extract `via`, `contribution`
calls `Error()` on the wrapper and its child. If either call recurses
through a cycle, the traversal budget cannot stop it. A mixed chain can
therefore also exhaust the stack during rendering.

## maxChainDepth is not the depth it bounds

`logValue` spends two units of the traversal budget per `StructuredError`
layer, the loop's own decrement plus the one it passes down, so a constant
named for 100 layers gives up at around half that. The name says one thing and
the behaviour is another.

`Attrs` is the record flattened, so it inherits the bound rather than applying
its own, and the two now truncate together. Not quite exactly: `Value` spends
one unit recognising the outermost layer before delegating, so `Attrs` starts a
unit poorer and gives out one layer sooner. Measured on a chain of `Wrap` calls
over a sentinel, the record carries 51 layers intact and `Attrs` 50, leaving a
single-layer window where the record is complete and `Attrs` is truncated. The
exact boundary depends on the shape of the chain, so treat those as the scale
rather than as a contract.

The marker `serrors: chain truncated` deliberately quotes no fixed depth.
`Attrs(err)` starts with `Value(err)`, so they share the same starting
budget. The difference above is with a direct `LogValue()` call.

## A foreign LogValuer can produce a duplicate key

If such a value returns a group that already contains a key this package also
emits, `withVia` prepends its own and the key appears twice. Observed with a
value whose group holds `via`:

```json
{"op":"outer","cause":{"via":"wrapper text","via":"mine","x":"1"}}
```

`Attrs` reports the same duplication rather than resolving it, returning two
attributes with the identical key `cause.via`. The collision policy applies to
the immediate fields of each structured layer. A foreign group is supplied
by another implementation, which can also emit its own duplicate keys.

## StructuredError cannot carry multiple causes

`StructuredError.Unwrap() error` returns one cause. Go does not allow
two methods named `Unwrap` with different return types on the same type.
For multiple failures, pass an `errors.Join` result to `Wrap`. The outer
layer has one cause and the join provides `Unwrap() []error`. Standard
`errors.Is` and `errors.As` search those branches.

## ErrAttr is exported and reaches nothing

`ErrAttr` and its three constants, `Cause`, `Operation` and `Via`, are
exported, and no exported function takes one as a parameter or returns one.
The only thing a caller can do with them is call `String`, to name a key when
writing a log query without hardcoding the literal:

```go
query := serrors.Operation.String() + ":getUserProfile"
```

Whether that earns three exported constants and an exported type, or whether
the keys should simply be documented strings, is open.

## Flattened paths can coincide

Reserved names are handled when rendering each structured layer, including
fields assigned after construction. That check covers only the layer's
immediate keys. An attribute named `cause.op` and a nested operation can
both render as `cause.op` in `Attrs`. A group can also contain an `op` leaf.
A suffix match cannot identify a trusted operation. See the
[response example](examples/attrs/main.go) and [boundary tests](docs/boundary_test.go).
