# serrors architecture

serrors keeps the original Go error and its context together. A caller
can inspect the cause, write a structured log or extract fields for a
different destination.

## Introduction

A function that checks an import row needs to report what went wrong.
It shouldn't have to know how the entire import will be handled.
One caller may stop at the first error. Another may collect rejected
rows and send a single report.

The package separates those choices by carrying data on the error
until the caller needs it. Constructing the error does no logging.
The representation a caller asks for determines which data it sees.

## Follow one rejected row

In the [Quickstart](learn.md), row 17 has no product code.

1. `checkRow` calls `Wrap` with the operation name, the missing-code
   sentinel and an integer attribute named `row`. The result holds
   all three values.
2. Printing the error calls `Error`. The message names the operation
   and cause. The row number is still on the error.
3. `errors.Is` follows `Unwrap` to the original sentinel. It can
   recognise the failure on row 17 or row 23 with the same check.
4. The caller passes the error to the logger. The JSON handler calls
   `LogValue` to get a group and writes `row` as a number. The
   handler's `ReplaceAttr` callback omits the timestamp.

If the caller handles the failure without logging, the JSON record
never needs to be built.

## One error, three contracts

[StructuredError](../serrors.go) holds an operation name, one cause and a
slice of typed attributes. Each method serves a different consumer.

- `Error()` formats the operation and cause for a reader. It leaves out
  the layer's attributes.
- `Unwrap() error` returns the original cause for standard Go traversal.
  A join can occupy that single slot and supply its own branches.
- `LogValue()` constructs a group for slog. The operation and fields
  stay together, with the cause nested under its own key.

![A wrapped error supports text and Go matching. Value builds a nested log value and Attrs flattens its leaves before any handler policy runs.](assets/representations.svg)

`Wrap` stores the supplied fields. It does not snapshot data behind
pointers or copy a slice passed with `fields...`. Treat the error and its
context as immutable after sharing them.

## Which decisions belong to the application?

The [first implementation](https://github.com/tedla-brandsema/serrors/blob/632f168a715137ba1101a218f04c291125fa68c7/serrors.go)
stored fields in a map and extracted trace and span IDs from a context.
Version 0.2.0 takes `slog.Attr` values and leaves tracing to the caller.
The three method signatures survived both designs. The compiler checks
two named interfaces, `error` and `slog.LogValuer`, and the unnamed
`interface{ Unwrap() error }` recognized by the standard library.

The package chooses the shape **inside** a structured error group,
including `op`, `cause` and `via`. The application chooses the key
**around** that group, the record message and level, and the handler.
A lower layer can return the error without receiving a logger. A handler
can then apply a common field policy wherever the error originated.

This distinction matters when two operations fail. A caller can
[log the failures under separate names](cookbook.md#name-two-failures-in-one-record)
or return a join for callers to inspect. Neither decision belongs to
the code that first attached a field.

## Rendering mixed chains

The [profile lookup](cookbook.md#keep-context-across-packages) passes a
structured error through `fmt.Errorf`. The function in the middle needs
no dependency on serrors. Its choice of formatting verb matters to both
the caller and the log.

![With %w the original database error still matches and the numeric user ID survives. With %v only the message reaches the service.](assets/wrapping.svg)

With `%w`, the service can still match `sql.ErrNoRows`. Rendering
the error preserves `user_id` and adds the middle function's words
under `via`. With `%v` there is no underlying error for the renderer
to recover. The [comparison test](boundary_test.go) checks the fields
and the sentinel match in both cases.

`Value` accepts any error at the logging call. The internal `causeValue`
function decides how to render each layer, in this order.

1. For a structured layer, normalize its local field names, add `op` and
   render its child under `cause` if present.
2. A foreign `slog.LogValuer` supplies its own representation. That
   takes precedence even if the error also exposes children.
3. For `Unwrap() []error`, render each child independently under its
   decimal index. Two failures can both have a `field` without colliding.
4. For an ordinary single wrapper, compare the parent and child messages
   and continue down the chain. If structure appears below, keep the
   wrapper's contribution as `via`. If the rest is plain text, keep the
   entire remaining message as one string.

The message comparison is a heuristic. It removes the first occurrence
of the child message and trims surrounding separators. If the wrapper
rewrites that message entirely, its full text survives. Avoid embedding
sensitive data in wrapper text.

## Flattening and delivery

`Attrs` calls `Value`, then walks the resulting group. A nested group
adds a path segment. A leaf retains its slog value. The walk resolves
field values implementing `slog.LogValuer`. No handler has run at this
point, so a handler's redaction rules have no effect on a tracing span.

The [profile example](../examples/attrs/main.go) renders the same error
separately for the log and the span. The response exposes only approved
operation names. The [cookbook](cookbook.md#limit-a-public-response)
shows where the three outputs diverge.

## Where traversal stops

A depth budget limits how far the package follows causes. It cannot interrupt a
foreign `Error` method that recurses inside an opaque wrapper. Direct
`LogValue` and `Value` also enter the traversal at different points.
Read the [known limitations](../KNOWN.md) before relying on behavior
near the depth limit or treating a flattened path as unique.
