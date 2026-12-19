# Cookbook

[Find a recipe](#find-an-example) for keeping context through existing
Go code, deciding when to retry, reporting several failures or choosing
which details to share.

## Introduction

A failed database call can be one step in a larger failure. Several
rejected form fields can be independent problems. A failed write and
a failed rollback can both matter, each for a different reason.

The relationship determines how to report the errors. Wrap a cause
to show how one operation led to another. Join independent failures
when the caller needs to check them together. Give failures separate
names in a log when readers need to know which operation played which
part.

### Prerequisites

You'll need Go 1.21 or newer, a plain-text editor and internet access
for the initial downloads. Each program simulates its inputs. It prints
to your terminal without making requests, writing to a database or
sending data to a logging service.

1. [Open a terminal in a fresh folder](learn.md#prepare-a-working-folder)
   and [add serrors v0.2.0](learn.md#add-serrors-to-your-program). Stop
   when you see `go.mod` and `go.sum`. Use a separate folder for each
   recipe to keep earlier edits.
2. Right-click the recipe's `main.go` link and choose **Save Link As**,
   or copy the complete program where provided. Save it as `main.go`
   beside `go.mod`. Check the directory with `pwd` and the filename with
   `ls`. If the editor added `.txt`, rename `main.go.txt` to `main.go`.
3. Run `go run main.go` in that folder. After an edit, save and repeat
   that command. If Go can't find the module, reopen the terminal in
   the folder that contains both `go.mod` and `main.go`.

The examples omit timestamps. The terminal prints each JSON record
on one line. The records below are indented to show the nesting.

<!-- recipes -->
## Find an example

1. [Keep context across packages](#keep-context-across-packages)
2. [Decide whether to retry](#decide-whether-to-retry)
3. [Report independent failures](#report-independent-failures)
4. [Name two failures in one record](#name-two-failures-in-one-record)
5. [Redact a field in a log](#redact-a-field-in-a-log)
6. [Limit a public response](#limit-a-public-response)
<!-- /recipes -->

---

**Example 1 of 6**

## Keep context across packages

A profile request fails because the database has no row for user 42.
The database code can attach the ID. The service knows its component
name. An older package between them adds the words `profile store`
using `fmt.Errorf`. You want one record at the end of the request
with all three pieces of information.

[Prepare a module](#prerequisites), save [main.go](https://raw.githubusercontent.com/tedla-brandsema/serrors/dcb1a5e6f16827bf44ef9c53df34b6299c02324a/examples/layers/main.go)
and run `go run main.go`. The program uses `sql.ErrNoRows` to simulate
the lookup. Only the request handler logs.

<!-- layers-output -->
```text
{
  "level": "ERROR",
  "msg": "request failed",
  "method": "GET",
  "path": "/users/42",
  "error": {
    "component": "user-service",
    "op": "getUserProfile",
    "cause": {
      "via": "profile store",
      "user_id": 42,
      "op": "findUser",
      "cause": "sql: no rows in result set"
    }
  }
}
```
<!-- end -->

Read `error.cause.user_id` as instructions for following the nested
objects. Open `error`, then `cause`, then look for `user_id`. The
middle package's words appear under `via` next to the numeric ID.

In `loadProfile`, change `"profile store: %w"` to `"profile store: %v"`.
Save and run again. The outer `component` survives, but its `cause`
is now the string `"profile store: findUser: sql: no rows in result set"`.
The request path still contains 42. The searchable `user_id` field is
gone because `%v` kept only the message. Restore `%w` to preserve both
the field and the [original cause](architecture.md#rendering-mixed-chains).

---

**Example 2 of 6**

## Decide whether to retry

A database that is temporarily unavailable might answer a second
request. Retrying a lookup for a missing row is unlikely to help.
Both errors come from `findUser`, so the operation name alone can't
tell you whether to try again.

[Prepare a module](#prerequisites), save [main.go](https://raw.githubusercontent.com/tedla-brandsema/serrors/dcb1a5e6f16827bf44ef9c53df34b6299c02324a/examples/controlflow/main.go)
and run `go run main.go`. The example allows at most two attempts.
`errors.Is` checks whether the cause is the retryable error
`errTransient`.

<!-- controlflow-output -->
```text
{
  "level": "WARN",
  "msg": "retrying",
  "error": {
    "user_id": 42,
    "attempt": 1,
    "op": "findUser",
    "cause": "database unavailable"
  }
}
{
  "level": "ERROR",
  "msg": "request failed",
  "status": 404,
  "error": {
    "user_id": 42,
    "attempt": 2,
    "op": "findUser",
    "cause": "sql: no rows in result set"
  }
}
HTTP 404 Not Found
```
<!-- end -->

The first attempt produces a warning and a retry. The second returns
`sql.ErrNoRows`. The program's `statusFor` function uses `errors.As`
to find the first `*serrors.StructuredError` and maps `findUser` to
404. That status is a choice made by this example.

Change `if attempt == 1` to `if attempt <= 2` and run again. Both
attempts now fail with `database unavailable`. The example prints
two retry warnings and still ends with 404, even though no third
attempt runs and no lookup established that a row was missing.

Keep both simulated failures in place and fix the two decisions.

1. In `run`, change `if !errors.Is(err, errTransient) {` to
   `if !errors.Is(err, errTransient) || attempt == 2 {`. This stops
   the loop before a warning when no attempts remain.
2. In `statusFor`, replace just the `return http.StatusNotFound` line
   under `case "findUser":` with the following code.

```go
if errors.Is(err, sql.ErrNoRows) {
	return http.StatusNotFound
}
return http.StatusServiceUnavailable
```

Save and run again. You should see one retry warning and a final line
of `HTTP 503 Service Unavailable`. Restore `if attempt == 1` and run
once more. The missing row still produces 404. This policy covers the
two causes simulated here.

---

**Example 3 of 6**

## Report independent failures

An account form contains an incomplete email address, an empty name
and an age below the minimum. Reporting just the first problem makes
the person submit again to discover the next one. Each failure also
needs its own `field` value.

[Prepare a module](#prerequisites), save [main.go](https://raw.githubusercontent.com/tedla-brandsema/serrors/dcb1a5e6f16827bf44ef9c53df34b6299c02324a/examples/validation/main.go)
and run `go run main.go`. Each check creates a separate error.
`errors.Join` gathers them, and one outer `Wrap` names the operation
that failed.

<!-- validation-output -->
```text
{
  "level": "ERROR",
  "msg": "validation failed",
  "error": {
    "form": "signup",
    "op": "createAccount",
    "cause": {
      "0": {
        "field": "email",
        "op": "checkEmail",
        "cause": "not an address"
      },
      "1": {
        "field": "name",
        "op": "checkName",
        "cause": "must not be empty"
      },
      "2": {
        "field": "age",
        "submitted": 12,
        "op": "checkAge",
        "cause": "must be 18 or older"
      }
    }
  }
}
{
  "level": "INFO",
  "msg": "checks",
  "email_rejected": true,
  "name_rejected": true,
  "age_rejected": true
}
```
<!-- end -->

The age is in branch `2`. Only that branch carries `submitted`. The
second record shows that `errors.Is` can still recognise each cause.

Change `Name: ""` to `Name: "Ada"` and run again. The age moves to
branch `1` and `name_rejected` becomes `false`. Use the field name to
identify the input when giving feedback. The index depends on which
checks failed.

Now change `Email: "ada"` to `Email: "ada@example.com"` and `Age: 12`
to `Age: 18`. Run again. The program finishes silently. With no
failures `errors.Join` returns nil and the caller skips `Wrap`.
The email check only looks for an at sign in this demonstration.

---

**Example 4 of 6**

## Name two failures in one record

A save fails and the attempt to undo it loses its connection. An
operator looking for failed rollbacks needs a stable place to look,
even if the order in which the program reports the failures changes.

[Prepare a module](#prerequisites), save this complete program as
`main.go` and run `go run main.go`. It simulates both failures. The
logger gets two named values. The code that checks the causes gets
one joined error.

<!-- recovery -->
```go
package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/tedla-brandsema/serrors"
)

func main() {
	// Simulate a failed write followed by a failed rollback.
	rejected := errors.New("write rejected")
	disconnected := errors.New("connection lost")
	writeErr := serrors.Wrap("save", rejected)
	rollbackErr := serrors.Wrap("undo", disconnected)

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	}))
	logger.Error("save failed",
		slog.Any("write", serrors.Value(writeErr)),
		slog.Any("rollback", serrors.Value(rollbackErr)),
	)

	joined := errors.Join(writeErr, rollbackErr)
	fmt.Println("write failed:", errors.Is(joined, rejected))
	fmt.Println("connection lost:", errors.Is(joined, disconnected))
}
```
<!-- end -->

<!-- recovery-output -->
```text
{
  "level": "ERROR",
  "msg": "save failed",
  "write": {
    "op": "save",
    "cause": "write rejected"
  },
  "rollback": {
    "op": "undo",
    "cause": "connection lost"
  }
}
write failed: true
connection lost: true
```
<!-- end -->

The log has separate `write.op` and `rollback.op` paths. Both checks
succeed. Remove `rollbackErr` from the call to `errors.Join` so it reads
`errors.Join(writeErr)`, then run again. The record still describes
both failures. Only the last line changes to `connection lost: false`.
The log describes the errors you passed to the logger, independently
of what you returned to Go code.

---

**Example 5 of 6**

## Redact a field in a log

An account registration fails because the address is already in use.
You want to remove email addresses in one place, without relying on
every caller to remember a particular message format.

[Prepare a module](#prerequisites), save [main.go](https://raw.githubusercontent.com/tedla-brandsema/serrors/dcb1a5e6f16827bf44ef9c53df34b6299c02324a/examples/redaction/main.go)
and run `go run main.go`. Keep the fictional address in the example.
The first record deliberately prints it in full.

<!-- redaction-output -->
```text
{
  "level": "ERROR",
  "msg": "signup failed",
  "built_with": "fmt.Errorf",
  "error": "createAccount: address ada@example.com already registered"
}
{
  "level": "ERROR",
  "msg": "signup failed",
  "built_with": "serrors",
  "error": {
    "email": "sha256:b5fc85e5",
    "op": "createAccount",
    "cause": "address already registered"
  }
}
```
<!-- end -->

The same `ReplaceAttr` callback handles both records. In the first,
the address is inside a message. The callback sees an attribute called
`error`. In the second, it sees an attribute called `email` and
replaces its value with a short hash. That hash is predictable and can
collide. It only demonstrates that the handler found the field.

To drop the field, replace `return slog.String(a.Key, hash(a.Value.String()))`
with `return slog.Attr{}` and run again. The second record keeps the
operation and cause but loses `email`. The first still exposes the
address. Keep private data out of messages as well as fields you
intend to publish.

---

**Example 6 of 6**

## Limit a public response

A failed profile lookup needs to reach three audiences. An internal log
needs a nested account of the failure. A tracing span, which records
work done during a request, needs individual attributes. The client
should receive a short explanation without the user ID or database
message.

[Prepare a module](#prerequisites), save [main.go](https://raw.githubusercontent.com/tedla-brandsema/serrors/dcb1a5e6f16827bf44ef9c53df34b6299c02324a/examples/attrs/main.go)
and run `go run main.go`. The span and response are both local examples.
The span prints its fields and the response prints a JSON body.

<!-- attrs-output -->
```text
{
  "level": "ERROR",
  "msg": "request failed",
  "error": {
    "component": "user-service",
    "op": "getUserProfile",
    "cause": {
      "user_id": 42,
      "op": "findUser",
      "cause": "sql: no rows in result set"
    }
  }
}
span GET /users/42
  component=user-service
  op=getUserProfile
  cause.user_id=42
  cause.op=findUser
  cause.cause=sql: no rows in result set
response {"message":"could not load profile","details":{"cause.op":"findUser","op":"getUserProfile"}}
```
<!-- end -->

![The log and span carry the user ID. Only a fixed message and two approved operation names reach the response.](assets/consumers.svg)

The log receives `Value(err)`. The span receives `Attrs(err)` and
includes `cause.user_id`. A filter on the logger won't change the span.
Filter each destination separately.

In `getUserProfile`, replace `serrors.Wrap("findUser",` with
`serrors.Wrap("lookupAccount",`. Run again. The new name appears in
the log and span. The response drops `cause.op` because the allowed
name for that path is still `findUser`.

The response builder checks both the exact path and the allowed value.
A [dotted key can have more than one origin](reference.md#key-collisions).
If operation names are internal, leave the details out and return
only a public message.
