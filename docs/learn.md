# Follow a failed lookup

Start with [the layers program](../examples/layers/main.go). Run
`go run ./examples/layers` from the repository root. The program simulates
a missing row, so it needs neither a database nor an HTTP server.

## Keep the context where it is known

The repository knows the user ID. It attaches that integer to the error.
The middle layer uses ordinary Go wrapping. The service adds the component
name without unpacking the database error.

<!-- layers -->
```go
// findUser is the repository. It knows which user was asked for, and that is
// the only place in the program that knows it.
func findUser(id int) error {
	// Pretend this came back from db.QueryRow(...).Scan(...).
	return serrors.Wrap("findUser", sql.ErrNoRows, slog.Int("user_id", id))
}

// loadProfile is a layer that predates serrors, or belongs to someone else.
// It wraps with fmt.Errorf, which is what most Go code does.
func loadProfile(id int) error {
	if err := findUser(id); err != nil {
		return fmt.Errorf("profile store: %w", err)
	}
	return nil
}

// getUserProfile is the service layer. It adds what it knows, which is which
// component this is, and nothing about the user.
func getUserProfile(id int) error {
	if err := loadProfile(id); err != nil {
		return serrors.Wrap("getUserProfile", err, slog.String("component", "user-service"))
	}
	return nil
}
```
<!-- end -->

Before looking at the output, predict where `user_id` and the words
`profile store` will appear. The request handler knows the method and path.
It logs those separately and passes `serrors.Value(err)` as the `error`
attribute. The example removes timestamps to make the output repeatable.

## Read the record

<!-- record -->
```json
{"level":"ERROR","msg":"request failed","method":"GET","path":"/users/42","error":{"component":"user-service","op":"getUserProfile","cause":{"via":"profile store","user_id":42,"op":"findUser","cause":"sql: no rows in result set"}}}
```
<!-- end -->

| Path in the JSON record | Why it is there |
| --- | --- |
| `method` and `path` | The handler adds request context. |
| `error.component` and `error.op` | The service names itself and the operation that failed. |
| `error.cause.via` | The middle wrapper added `profile store` around its cause. |
| `error.cause.user_id` | The repository supplied 42 as an integer. |
| `error.cause.cause` | The database sentinel supplies the final message. |

`errors.Is(err, sql.ErrNoRows)` still succeeds. The record is one way
to present the error. The caller can still branch on the original cause.

## Try changing the wrapper

In a scratch copy, change `%w` to `%v` in `loadProfile`. The message reads
the same, but the wrapper now has no child to follow. The service still
supplies its own fields. Its `cause` becomes a string, the numeric ID
disappears and the sentinel no longer matches. The [comparison test](boundary_test.go)
checks both paths with `go test ./docs -run TestWrappingVerb -v`.

Next, [inspect joined failures](cookbook.md#report-independent-failures)
or [trace the renderer](architecture.md).
