# Behaviour before v0.2

Captured from `go test -run TestCharacterisation -v` on branch `v0.2`, commit
of task 1, before any behavioural change. Records are produced by
`slog.NewJSONHandler` with the `time` attribute stripped.

## Two layers of wrapping: the inner layer's fields are lost

From `TestCharacterisation_NestedCauseIsFlattened`, with inner
`New("readUserFromDB", "", sql.ErrNoRows, slog.Int("user_id", 42))` wrapped in
`New("getUserProfile", "", inner, slog.String("component", "user-service"))`.

```json
{"level":"ERROR","msg":"getUserProfile: readUserFromDB: sql: no rows in result set","error":{"component":"user-service","op":"getUserProfile","cause":"readUserFromDB: sql: no rows in result set"}}
```

`user_id` appears nowhere. The inner error was flattened into the `cause`
string by `e.Err.Error()`.

## Reserved key collision: duplicate keys in one JSON object

From `TestCharacterisation_ReservedKeyCollision`, with
`New("getUserProfile", "", sql.ErrNoRows, slog.String("op", "caller-supplied"), slog.String("cause", "caller-supplied"))`.

```json
{"level":"ERROR","msg":"getUserProfile: sql: no rows in result set","error":{"op":"caller-supplied","cause":"caller-supplied","op":"getUserProfile","cause":"sql: no rows in result set"}}
```

`op` and `cause` each occur twice inside `error`. Which one a consumer sees
depends on its JSON parser.

## ErrAttr bounds

From `TestCharacterisation_ErrAttrOutOfRange`: `ErrAttr(2).String()` panics.

```
runtime error: index out of range [2] with length 2
```
