# serrors

Errors that carry structured context, for `log/slog`.

[Overview](docs/index.md) · [Learn](docs/learn.md) · [Reference](docs/reference.md) · [Cookbook](docs/cookbook.md) · [Architecture](docs/architecture.md)

Two layers of wrapping produce one log record.

```json
{"level":"ERROR","msg":"request failed","error":{"component":"user-service","op":"getUserProfile","cause":{"user_id":42,"op":"readUserFromDB","cause":"sql: no rows in result set"}}}
```

`user_id` was known in the database layer. The decision to log was taken at the
boundary. Nothing in between formatted it into a sentence.

For the reasoning behind the package, read Tedla Brandsema’s
[Structured Errors in Go](https://tedla.dev/writing/articles/structured-errors-in-go.html).
The article sketches an earlier type with a `Msg` field. For v0.2.0 use
[Wrap](#use) with an operation and a cause.

## Install

```
go get github.com/tedla-brandsema/serrors@v0.2.0
```

Requires Go 1.21 or later. Uses only the standard library.
[Release history](CHANGELOG.md) · [Known limitations](KNOWN.md)

Run `go run ./examples/layers` from a checkout for a [complete program](docs/learn.md).
The snippets below illustrate individual operations.

## Use

One constructor. `Wrap` takes an operation name, the error underneath, and any
number of `slog.Attr`. Every error wraps something; where there is nothing to
wrap, name the failure with `errors.New` so callers can still match it.

```go
func readUserFromDB(ctx context.Context, id int) (*User, error) {
	if err := row.Scan(&u.Name); err != nil {
		return nil, serrors.Wrap("readUserFromDB", err, slog.Int("user_id", id))
	}
	return &u, nil
}

var errMissingFile = errors.New("missing file")

func loadConfig(path string) (*Config, error) {
	if !exists(path) {
		return nil, serrors.Wrap("loadConfig", errMissingFile, slog.String("path", path))
	}
	...
}
```

At the boundary:

```go
logger.Error("request failed", slog.Any("error", serrors.Value(err)))
```

`Value` renders any error, whatever its outermost layer is. See
[Mixed chains](#mixed-chains) for why that matters and what happens without it.

Only wrap failures. `Wrap` always returns a non-nil error, even with a nil cause.
`Error()` reads `"op: cause"`, or the operation alone when there is no cause.

Passing a structured error directly lets slog defer rendering for disabled
records. An explicit `Value(err)` runs before the logger checks the level.
See [evaluation time](docs/reference.md#evaluation-time).

## Getting the context back as data

`Attrs` returns the log record's error group, flattened, with keys joined along
the path by `.`:

```go
for _, a := range serrors.Attrs(err) {
	fmt.Printf("%s=%v\n", a.Key, a.Value)
}
// component=user-service
// op=getUserProfile
// cause.user_id=42
// cause.op=readUserFromDB
// cause.cause=sql: no rows in result set
```

`Attrs` calls `Value` and walks its result before any handler filtering.
Use a separate policy for [each destination](docs/cookbook.md#limit-a-public-response). Joined branches are told apart by index, which is what keeps siblings
carrying the same field key from being confused with one another:

```
form=signup
op=validateUser
cause.0.field=email  cause.0.op=checkEmail  cause.0.cause=not an address
cause.1.field=name   cause.1.op=checkName   cause.1.cause=empty
```

## Mixed chains

Real chains are not wrapped with one library. A layer wrapped with `fmt.Errorf`
and `%w` does not hide the structure beneath it:

```go
inner  := serrors.Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42))
middle := fmt.Errorf("query layer: %w", inner)
outer  := serrors.Wrap("getUserProfile", middle, slog.String("component", "user-service"))
```

```json
{"error":{"component":"user-service","op":"getUserProfile","cause":{"via":"query layer","user_id":42,"op":"readUserFromDB","cause":"sql: no rows in result set"}}}
```

`user_id` survives, and the text the middle layer added is kept under `via`.
This works for any error type that wraps opaquely, not just `fmt.Errorf`.

This is why the boundary above uses `Value`. With `fmt.Errorf`
as the outer wrapper, the JSON handler sees an ordinary error and records
only its message.

```go
err := fmt.Errorf("boundary: %w", inner)

logger.Error("request failed", slog.Any("error", err))                  // message only
logger.Error("request failed", slog.Any("error", serrors.Value(err)))   // structured
```

```json
{"error":"boundary: readUserFromDB: sql: no rows in result set"}
{"error":{"via":"boundary","user_id":42,"op":"readUserFromDB","cause":"sql: no rows in result set"}}
```

## Collision policy

`op`, `cause` and `via` are reserved. A caller attribute using one of them is
not dropped and does not produce a duplicate JSON key. It is re-keyed:

```go
serrors.Wrap("getUserProfile", sql.ErrNoRows, slog.String("op", "caller-supplied"))
```

```json
{"error":{"field_op":"caller-supplied","op":"getUserProfile","cause":"sql: no rows in result set"}}
```

If `field_op` is taken as well, the next free `field_op2`, `field_op3` is used.
Two caller attributes with the same key collapse to the last value.
This rule applies within one layer. [Dotted paths may still coincide](docs/reference.md#key-collisions).

## Interop

`StructuredError` implements `Unwrap`, so the standard library works unchanged:

```go
errors.Is(err, sql.ErrNoRows)   // true through any number of layers

var se *serrors.StructuredError
errors.As(err, &se)             // the outermost layer
```

`errors.Join` is supported: joined children are rendered as a group keyed by
index, and `Attrs` walks into them.

## Examples

Five runnable programs are in [examples/](examples), covering layered chains,
lateral validation errors, `errors.Is` and `errors.As` interop, redacting a
field that a formatted message could not have given up, and feeding `Attrs`
into a span and a response body. Each one asserts its own output.

## Development

Run `go test -race -count=1 ./...` to check the library, programs and guides.
After changing a program, review its expected output in the adjacent test and
[examples index](examples/README.md). Run `go test ./docs -run TestLesson -update`
to refresh the lesson from the layers program and its verified output.

## Licence

MIT. See [LICENSE](LICENSE).
