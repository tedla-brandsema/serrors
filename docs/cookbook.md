# serrors cookbook

Run the programs from the repository root. Each link leads to the
[checked output](../examples/README.md) and each program includes its own
logger setup.

## Keep context across packages

Run `go run ./examples/layers`. Use `Wrap` where the data is known and
`%w` in code that only adds text. At the logging boundary, use `Value`
to recover structure below an ordinary wrapper. Compare the
[record](../examples/README.md#layers) with the [lesson](learn.md).

## Decide whether to retry

Run `go run ./examples/controlflow`. The first attempt matches the
transient sentinel with `errors.Is`. The second fails differently.
`errors.As` finds the first structured layer, and the example maps its
operation to HTTP 404. That mapping belongs to the application. An extra
outer operation can change which layer matches first.
[Inspect both attempts](../examples/README.md#controlflow).

## Report independent failures

Run `go run ./examples/validation`. Wrap each rejected input with its
own `field`, join those errors, then wrap the join once for the form.
The [record](../examples/README.md#validation) gives email, name and age
separate branches. `cause.2.submitted` belongs only to age. Use the field
name for user feedback because branch indices depend on which checks failed.
Check the join for nil before wrapping a successful validation.

## Name two failures in one record

Suppose a write fails and the attempt to undo it fails too. When the
roles matter to a log query, name both at the call site. Given the two
non-nil errors, the [tested example](boundary_test.go) logs them together.

```go
logger.Error("save failed",
    slog.Any("write", serrors.Value(writeErr)),
    slog.Any("rollback", serrors.Value(rollbackErr)))
```

The handler can now query `write.op` and `rollback.op` independently.
If the caller also needs to match either cause, return
`errors.Join(writeErr, rollbackErr)`. Logging the join as one value
would identify the branches by position. Run
`go test ./docs -run TestNamedFailures -v` to check both decisions.

## Redact a field in a log

Run `go run ./examples/redaction`. Compare the [two records](../examples/README.md#redaction).
A `ReplaceAttr` callback can recognize `email` in the structured record.
In the formatted error the address is already part of a larger string.
The short hash demonstrates replacement. It is predictable and can collide.
Drop the attribute if the value must never reach the log.

## Limit a public response

Run `go run ./examples/attrs`. In the [three outputs](../examples/README.md#attrs),
the log keeps the nested cause, the span gets dotted keys and the response
contains a fixed message and two approved operation names.

![The log and span carry the user ID. Only the two approved operation paths and names reach the response details.](assets/consumers.svg)

The [response builder](../examples/attrs/main.go) matches both the full
path and the allowed string value. A suffix such as `.op` also matches
`internal.op`. Even an exact path can come from a caller field containing
a dot. If operation names should stay internal, leave the details out
and return only a public message. The example's span still receives every
field, so apply any required filtering to that destination separately.

[Overview](index.md) · [Key collisions](reference.md#key-collisions)
