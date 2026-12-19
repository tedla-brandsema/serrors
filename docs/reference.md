# serrors reference

[Go API for v0.2.0](https://pkg.go.dev/github.com/tedla-brandsema/serrors@v0.2.0)
· [Source](../serrors.go) · [Overview](index.md)

## Construct and inspect

| API | Contract |
| --- | --- |
| `Wrap(op string, err error, fields ...slog.Attr) *StructuredError` | Always returns a new layer. Check for failure before wrapping. |
| `(*StructuredError).Error()` | Returns `op: cause` or just the operation when the cause is nil. |
| `(*StructuredError).Unwrap()` | Returns the single cause unchanged. |
| `(*StructuredError).LogValue()` | Returns a group containing caller fields, `op` and an optional `cause`. |
| `Value(err error) slog.Value` | Renders from the supplied outermost error, including ordinary wrappers. |
| `Attrs(err error) []slog.Attr` | Returns leaves of the rendered group in traversal order with dotted keys. |

`Wrap("read", nil)` creates a non-nil error. If you need a new, matchable
failure, define a sentinel with `errors.New` and wrap it. Use `errors.Is`
for identity and `errors.As` for the first matching type. Both search
joined branches. `errors.Unwrap` stops at a join.

## Output shapes

| Input | Value | Attrs |
| --- | --- | --- |
| nil | Empty group, omitted by slog | nil |
| Plain error or entirely plain chain | String | nil |
| Structured error | Group | Local fields, `op` and any `cause` leaves |
| Ordinary wrapper over a structured layer | Group with `via` if the wrapper added text | `via` followed by the group's leaves |
| Joined causes under a structured error | Group under `cause` with numbered children | Paths such as `cause.0.field` and `cause.1.field` |
| Foreign log valuer | Its own `LogValue` result | A top-level non-group yields nil |

Several ordinary wrappers contribute to one `via` string, outermost first.
A wrapper around a foreign scalar log value puts the scalar under `cause`
if it contributes `via`. See the [rendering order](architecture.md#rendering-mixed-chains).

## Key collisions

`Operation.String()`, `Cause.String()` and `Via.String()` return `op`,
`cause` and `via`. These `ErrAttr` constants name the reserved keys.
At each structured layer, the last caller value for a repeated key occupies
its first position. A reserved caller key acquires the prefix `field_`.
If that name is taken, the suffix starts at 2 and increases until free.

The [collision test](boundary_test.go) assigns `op=old`, `field_op=taken`,
`op=new` and `cause.op=caller`. The operation itself is `load` and its
child is `read`. The caller's `op` becomes `field_op2=new`. Both
`cause.op=caller` and `cause.op=read` survive flattening. Dots are
literal in field names and also delimit paths. Converting the slice to
a map can discard one of those values.

## Evaluation time

Passing a structured error directly as `slog.Any("error", err)` lets slog
defer resolution for disabled records. Calling `serrors.Value(err)` as an
argument evaluates it before the logger sees the record. Use
`logger.Enabled(ctx, level)` first when this matters. Use `Value` when
an ordinary wrapper could otherwise hide structured fields.

## Limits

Keep chains acyclic. A very deep chain can produce `serrors: chain truncated`.
Opaque cycles can exhaust the stack, and foreign log valuers can emit duplicate
keys. See [KNOWN.md](../KNOWN.md) for the precise boundaries.
