# serrors architecture

serrors is one Go package. It separates collecting context from deciding
what to emit. Each caller adds a layer to an ordinary error chain. A
consumer can inspect that chain, render it for `log/slog` or extract
its fields without logging anything. The application owns the logger,
the decision to retry and the policy for publishing data.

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

`Value` accepts any error at the boundary. The internal `causeValue`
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

A depth budget limits the package's own descent. It cannot interrupt a
foreign `Error` method that recurses inside an opaque wrapper. Direct
`LogValue` and `Value` also enter the traversal at different points.
Read the [known limitations](../KNOWN.md) before relying on behavior
near the depth limit or treating a flattened path as unique.
