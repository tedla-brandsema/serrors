# Behaviour before v0.2

Use these historical records to recognise output from the earlier
API and compare it with [v0.2.0](reference.md). The old `New` calls
below are included for migration. Current programs use `Wrap`.

## Introduction

The [original tests](https://github.com/tedla-brandsema/serrors/blob/2d0eefcd4bff425d8d9ca5d2370c131e688336bf/serrors_test.go)
captured these results before the change. They used `slog.NewJSONHandler`
with timestamps removed. If a log query depends on a string cause or
a duplicate key, check its assumptions before switching versions.

## Nested errors lost their fields

From `TestCharacterisation_NestedCauseIsFlattened`, with inner
`New("readUserFromDB", "", sql.ErrNoRows, slog.Int("user_id", 42))` wrapped in
`New("getUserProfile", "", inner, slog.String("component", "user-service"))`.

```json
{"level":"ERROR","msg":"getUserProfile: readUserFromDB: sql: no rows in result set","error":{"component":"user-service","op":"getUserProfile","cause":"readUserFromDB: sql: no rows in result set"}}
```

`user_id` appears nowhere. The inner error was flattened into the `cause`
string by `e.Err.Error()`.

In v0.2.0 the inner error becomes a group. Look for `error.cause.user_id`.

## Reserved keys could occur twice

From `TestCharacterisation_ReservedKeyCollision`, with
`New("getUserProfile", "", sql.ErrNoRows, slog.String("op", "caller-supplied"), slog.String("cause", "caller-supplied"))`.

```json
{"level":"ERROR","msg":"getUserProfile: sql: no rows in result set","error":{"op":"caller-supplied","cause":"caller-supplied","op":"getUserProfile","cause":"sql: no rows in result set"}}
```

`op` and `cause` each occur twice inside `error`. Which one a consumer sees
depends on its JSON parser.

In v0.2.0 the caller's keys become `field_op` and `field_cause`.
See [key collisions](reference.md#key-collisions) for suffixes.

## ErrAttr bounds

From `TestCharacterisation_ErrAttrOutOfRange`: `ErrAttr(2).String()` panics.

```text
runtime error: index out of range [2] with length 2
```

In v0.2.0 the value 2 names `Via`. An out-of-range value such as
`ErrAttr(3)` formats as `unknown ErrAttr(3)`.

## Moving to Wrap

Keep the operation and cause. Move any extra data into `slog.Attr`
values. If the old message was the entire failure, create a cause with
`errors.New` and keep that value so callers can match it. For the
lookup above, the replacement for the inner call is this expression.

```go
serrors.Wrap("readUserFromDB", sql.ErrNoRows, slog.Int("user_id", 42))
```

See the [Quickstart](learn.md) for a complete program.
