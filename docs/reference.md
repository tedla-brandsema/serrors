# API reference

Use `Wrap` to add context to an error, `Value` to render a chain for
structured logging and `Attrs` to read its fields without writing a log.

## Choose a call

The [Quickstart](learn.md#add-serrors-to-your-program) uses
`github.com/tedla-brandsema/serrors` v0.2.0 with Go 1.21 or newer.
The package depends only on the standard library. See the [Go API](https://pkg.go.dev/github.com/tedla-brandsema/serrors@v0.2.0)
for full declarations and the [cookbook](cookbook.md) for complete programs.

| What you have | What you need | Use |
| --- | --- | --- |
| An error and details known at this point | Return both to the caller | `serrors.Wrap(op, err, fields...)` |
| A returned error | Match a known cause or find a type | `errors.Is` or `errors.As` |
| A `*serrors.StructuredError` | Let the logger render it when needed | `slog.Any("error", err)` |
| An error that another package may have wrapped | Preserve structured fields in a log | `slog.Any("error", serrors.Value(err))` |
| An error to pass to another system | Get an ordered slice of typed fields | `serrors.Attrs(err)` |
| Independent failures | Keep them individually matchable | `errors.Join(errs...)` |

## Construct and inspect

`Wrap(op string, err error, fields ...slog.Attr) *StructuredError`
always returns a new layer. Check `err != nil` before wrapping a
failure. `Wrap("read", nil)` creates an error that prints `read` and
has no cause. If you need a new cause, use `errors.New` and keep that
value so callers can match it.

The result exposes `Op string`, `Err error` and `Fields []slog.Attr`.
`Fields` contains the supplied attributes for this layer only. Passing
a slice with `fields...` shares its backing array. Treat the error and
any data referenced by the fields as immutable once shared.

| Method on `*StructuredError` | Result |
| --- | --- |
| `Error() string` | Return `op: cause` or the operation alone if the cause is nil. The layer's attributes are omitted. |
| `Unwrap() error` | Original cause, which can itself be a join. |
| `LogValue() slog.Value` | Group of local attributes followed by `op` and, if present, `cause`. |

Use `errors.Is(err, target)` to match a known error. For a structured
layer, declare `var layer *serrors.StructuredError` and call
`errors.As(err, &layer)`. Read `layer.Op` only if it returns true.
This finds the **first** matching layer, which may be the outer operation.

Both functions search joined branches. `errors.Unwrap` follows only a
single-cause wrapper and stops at a join. See [independent failures](cookbook.md#report-independent-failures).

## Output shapes

`Value(err error) slog.Value` starts at the outermost error.
`Attrs(err error) []slog.Attr` calls `Value` and walks the resulting
group in order. Each nested group adds a path segment. A leaf retains
its slog value, including its type. Neither call writes a log.

| Input | `Value` | `Attrs` |
| --- | --- | --- |
| nil | Empty group, omitted by the standard slog handlers | nil |
| Plain error or entirely plain chain | String containing the full message | nil |
| Structured error | Group with its local fields, operation and optional cause | Fields followed by `op` and any `cause` leaves |
| Ordinary wrapper over a structured layer | Group with `via` if the wrapper added text | `via` followed by the group's leaves |
| Join at the top level | Group with one entry per branch | Paths such as `0.op` and `1.op` for structured children |
| Join wrapped with `Wrap` | Branches nested inside `cause` | Paths such as `cause.0.field` and `cause.1.field` |
| Another type implementing `slog.LogValuer` | Its own `LogValue` result | nil for a top-level value that isn't a group |

The outer key you pass to `slog.Any` belongs to the log record. For
example, `error.cause.user_id` in the record becomes `cause.user_id`
in `Attrs(err)`. The [profile example](cookbook.md#limit-a-public-response)
shows both outputs.

Several ordinary wrappers contribute to one `via` string, outermost
first. If a wrapper adds text around a scalar from another log valuer,
the result groups `via` and `cause`. See the [rendering order](architecture.md#rendering-mixed-chains).

## Key collisions

`Operation.String()`, `Cause.String()` and `Via.String()` return `op`,
`cause` and `via`. These `ErrAttr` constants name the reserved keys.
An out-of-range value such as `ErrAttr(3)` formats as `unknown ErrAttr(3)`.

When rendering each structured layer, serrors keeps the last value of
a repeated key in its first position. It then prefixes a reserved
caller key with `field_`. If that name is taken it tries suffixes
starting at 2. The original `Fields` slice stays unchanged.

In the [collision test](boundary_test.go), the outer operation is
`load` and its child operation is `read`.

| Caller input in order | Flattened result | Reason |
| --- | --- | --- |
| `op=old`, `field_op=taken`, `op=new` | `field_op2=new`, `field_op=taken` | The final `op` wins and `field_op` is occupied. |
| A further field `cause.op=caller` | Both `cause.op=caller` and `cause.op=read` | A dot can be part of a field name or a path separator. |

Flattened keys can repeat. Converting the slice to a map can lose
a value. A group returned by a different log valuer can also supply
its own duplicate keys.

## Evaluation time

For a directly held `*StructuredError`, `slog.Any("error", err)`
lets the standard handler defer rendering. A disabled log call avoids
that work. An ordinary outer wrapper can hide the structured fields
if you pass it directly.

`serrors.Value(err)` runs as part of evaluating the call arguments,
even when the level is disabled. Guard expensive rendering with
`logger.Enabled(ctx, level)` before building the value. The
[evaluation test](boundary_test.go) checks the difference.

`Attrs` resolves values without running a handler's `ReplaceAttr`
callback. If a field must be removed from a span or a response, apply
that policy before sending the fields to that destination.

## Limits

Keep error chains acyclic. Deep chains can produce
`serrors: chain truncated`. A wrapper whose `Error` method recurses
through a cycle can exhaust the stack before traversal resumes.
See [known limitations](../KNOWN.md) for how the depth budget applies
to different calls.
