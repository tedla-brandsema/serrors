# serrors

Return Go errors with the context needed to investigate them. Attach
typed fields where a failure happens, then decide higher up whether
to retry, log the failure or pass selected details to another system.

[Overview](docs/index.md) · [Quickstart](docs/learn.md) · [Architecture](docs/architecture.md) · [Cookbook](docs/cookbook.md) · [API reference](docs/reference.md)

A log handler can remove an email address by key or preserve a row
number as an integer. The caller can still recognise the original
cause with `errors.Is`. The code that discovered the failure doesn't
need a logger.

## Install

With Go 1.21 or newer, run this command in the folder containing your
program's `go.mod`.

```sh
go get github.com/tedla-brandsema/serrors@v0.2.0
```

Starting from an empty folder? [Follow the Quickstart](docs/learn.md).
The library depends only on the standard library.

## Use

Consider a product import. A missing product code stops the import.
Every affected row has the same underlying problem, but the person
correcting the input needs to know which row to fix.

This fragment uses `errors`, `log/slog` and
`github.com/tedla-brandsema/serrors`. The [complete program](docs/learn.md#run-the-example)
includes the caller and logger setup.

<!-- check-row -->
```go
var errMissingCode = errors.New("missing product code")

func checkRow(row int, code string) error {
	if code == "" {
		return serrors.Wrap("checkRow", errMissingCode, slog.Int("row", row))
	}
	return nil
}
```
<!-- end -->

The caller can log `err` directly when its outer type is
`*serrors.StructuredError`. The example uses a JSON handler with
timestamps omitted. Run `go run ./examples/importrow` from the repository
root to see the result.

<!-- import-result -->
```text
checkRow: missing product code
matches missing code: true
{"level":"ERROR","msg":"import stopped","error":{"row":17,"op":"checkRow","cause":"missing product code"}}
```
<!-- end -->

The row number stays out of the text while remaining a number in the
log. Call `Wrap` only when a failure occurred. It always returns a
non-nil error, even with a nil cause.

## Getting the context back as data

Use `serrors.Attrs(err)` to get the fields as an ordered slice of
`slog.Attr` values. Groups become dotted paths. The returned fields
haven't passed through your logging handler. Choose what to share
[separately for each destination](docs/cookbook.md#limit-a-public-response).

## Mixed chains

An ordinary `fmt.Errorf` wrapper with `%w` preserves the cause. The
outer wrapper might expose only text to a logger. Use `Value` when
you don't control the outermost error type.

```go
logger.Error("request failed", slog.Any("error", serrors.Value(err)))
```

[Follow a failed lookup](docs/cookbook.md#keep-context-across-packages)
to see the wrapper's text under `via` and the user ID under the
operation that supplied it. Check [evaluation time](docs/reference.md#evaluation-time)
when the log level may be disabled.

## Collision policy

The keys `op`, `cause` and `via` are reserved. A caller field named
`op` becomes `field_op` when rendered. See [key collisions](docs/reference.md#key-collisions)
for repeated names and ambiguous dotted paths.

## Interop

Use `errors.Is` for a known cause and `errors.As` for the first matching
type. To carry several independent causes, wrap the result of
`errors.Join` after checking it for nil. The log shows each branch
under its own index.

For the design decisions behind the package, read Tedla Brandsema's
[Structured Errors in Go](https://tedla.dev/writing/articles/structured-errors-in-go.html).
The article sketches an earlier type with a `Msg` field. For the
current API use `Wrap` with an operation and a cause.

## Examples

The [examples index](examples/README.md) includes complete programs,
checkout commands and exact output. The [cookbook](docs/cookbook.md)
explains how to change the inputs and interpret the results.

## Development

Run `go test -race -count=1 ./...` to check the library, programs and
guides. After changing a program, review its tests and the expected
output in the [examples index](examples/README.md). Run
`go test ./docs -run TestLesson -update` to refresh the published blocks
and cookbook numbering, then review the diff and rerun the tests.

[Release history](CHANGELOG.md) · [Known limitations](KNOWN.md)

## Licence

MIT. See [LICENSE](LICENSE).
