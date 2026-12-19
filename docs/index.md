# serrors overview

A database call knows which user it was looking for. A request handler
knows whether the failure matters after retries. With serrors the database
code can return the user ID as data and leave the logging decision to the
handler. The error still participates in Go's standard error matching.

## Why carry fields on an error?

With `fmt.Errorf("findUser user_id=%d: %w", id, err)` the caller can
still match the cause, but the ID is part of a string. Logging at the
database call preserves the numeric field, but a successful retry may
make that record unnecessary. Logging at every layer can turn one
failure into several reports.

Carrying the ID as an attribute lets the handler decide once, with the
outcome and the request context in hand. It can also [remove an email by
key](cookbook.md#redact-a-field-in-a-log) before writing the record.
That ability to apply one policy across call sites motivated the package.

## Choose the representation

| What do you need? | Use |
| --- | --- |
| Add context while returning an error | `Wrap` with an operation name, a cause and optional `slog.Attr` values |
| Retry a known failure or find a typed error | `errors.Is` or `errors.As` on the original chain |
| Read the failure as text | `Error()` for operation names and cause text |
| Log an error that may contain several wrapper types | `Value` for a nested `slog.Value` |
| Feed fields into a tracing span | `Attrs` for dotted paths and typed values |

When an ordinary sentinel and `errors.Is` tell you everything you need,
keep the sentinel. Add a layer where the caller has context worth carrying.

## When to adapt the design

Use serrors if nested operations, causes and intermediary messages suit
your consumers. If your application already has a required exception
schema, start with the [three Go contracts](architecture.md#one-error-three-contracts)
and implement the representation your handler needs. The author explains
that trade-off in [Structured Errors in Go](https://tedla.dev/writing/articles/structured-errors-in-go.html).

## Guides

- [Learn](learn.md) follows one lookup through three layers and checks the resulting record.
- [Reference](reference.md) covers the public API, key collisions, join behavior and limits.
- [Cookbook](cookbook.md) covers retry decisions, validation, redaction and public responses.
- [Architecture](architecture.md) explains how the error chain becomes a group and a list of paths.

## Versions

[Install v0.2.0](../README.md#install) with Go 1.21 or later.
[Release history](../CHANGELOG.md) distinguishes the tagged library from
changes to these examples. [Behaviour before v0.2](behaviour-before.md)
records the old failure cases. Its `New` calls belong to that historical API.
