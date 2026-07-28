# Examples

Five programs, each self-contained and runnable. The outputs pasted below are
asserted by a test next to each `main.go`, so they cannot drift from what the
code actually prints: `go test ./...` from the repository root covers all five.

Each example duplicates its own handler setup rather than sharing a helper, so
any one of these files can be lifted whole into another program.

## layers

The case the package is for. A repository knows the `user_id`, an HTTP handler
three layers up decides to log, and nothing in between formats it into a
sentence. The middle layer wraps with `fmt.Errorf`, because real chains have
one of those, which shows both the `via` key and that a foreign wrapper no
longer collapses everything beneath it.

```
go run ./examples/layers
```

```json
{"level":"ERROR","msg":"request failed","method":"GET","path":"/users/42","error":{"component":"user-service","op":"getUserProfile","cause":{"via":"profile store","user_id":42,"op":"findUser","cause":"sql: no rows in result set"}}}
```

## validation

Lateral errors. Every field that failed validation is reported, each with the
context that belongs to it, combined with `errors.Join` and wrapped once with
the operation. Each branch sits under its own index rather than overwriting its
siblings, and each is still individually answerable with `errors.Is`.

```
go run ./examples/validation
```

```json
{"level":"ERROR","msg":"validation failed","error":{"form":"signup","op":"createAccount","cause":{"0":{"field":"email","op":"checkEmail","cause":"not an address"},"1":{"field":"name","op":"checkName","cause":"must not be empty"},"2":{"field":"age","submitted":12,"op":"checkAge","cause":"must be 18 or older"}}}}
{"level":"INFO","msg":"checks","email_rejected":true,"name_rejected":true,"age_rejected":true}
```

## controlflow

Structure and control flow at once. `errors.Is` finds a sentinel through the
wrapping and retries a transient failure, `errors.As` pulls out the
`*StructuredError` so its `Op` maps to a status code, and the fields ride along
into the record. Adding structure cost nothing the standard library gave you,
which is what separates this from hanging a map off an error.

```
go run ./examples/controlflow
```

```json
{"level":"WARN","msg":"retrying","error":{"user_id":42,"attempt":1,"op":"findUser","cause":"database unavailable"}}
{"level":"ERROR","msg":"request failed","status":404,"error":{"user_id":42,"attempt":2,"op":"findUser","cause":"sql: no rows in result set"}}
HTTP 404 Not Found
```

## redaction

The same failure built twice, and one handler that hashes anything keyed
`email` for every record in the process. It works on the second and cannot work
on the first: a value formatted into a message has no key left to match, so
nothing downstream can find it again without guessing at its shape.

```
go run ./examples/redaction
```

```json
{"level":"ERROR","msg":"signup failed","built_with":"fmt.Errorf","error":"createAccount: address ada@example.com already registered"}
{"level":"ERROR","msg":"signup failed","built_with":"serrors","error":{"email":"sha256:b5fc85e5","op":"createAccount","cause":"address already registered"}}
```

## attrs

`Attrs` feeding consumers that are not log records. One call fills the record, a
tracing span, and the JSON body returned to the client. The dotted paths are
already the shape a span expects, and they are what lets the response select the
operation trail by last path segment.

The span is internal and gets everything. The response body is an allowlist,
naming what may leave rather than what may not, so a field added anywhere in the
stack does not reach the client by default.

```
go run ./examples/attrs
```

```
{"level":"ERROR","msg":"request failed","error":{"component":"user-service","op":"getUserProfile","cause":{"user_id":42,"op":"findUser","cause":"sql: no rows in result set"}}}
span GET /users/42
  component=user-service
  op=getUserProfile
  cause.user_id=42
  cause.op=findUser
  cause.cause=sql: no rows in result set
response {"message":"could not load profile","details":{"cause.op":"findUser","op":"getUserProfile"}}
```
