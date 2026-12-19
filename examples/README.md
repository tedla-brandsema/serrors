# serrors examples

Each folder contains a standalone Go program. From a checkout, open
a terminal in the repository root, where `go.mod` and `examples` appear
together. Use Go 1.21 or newer. The commands below run the local source.
If you're starting without a checkout, use the [Quickstart](../docs/learn.md)
or a [cookbook recipe](../docs/cookbook.md#find-an-example).

The [documentation tests](../docs/docs_test.go) compare these exact
outputs with the programs before updating the guides. Run `go test ./...`
from the repository root to verify them.

## importrow

The [Quickstart](../docs/learn.md) prints a missing product code error,
checks its original cause and writes the row number as a JSON number.

```sh
go run ./examples/importrow
```

```text
checkRow: missing product code
matches missing code: true
{"level":"ERROR","msg":"import stopped","error":{"row":17,"op":"checkRow","cause":"missing product code"}}
```

## layers

[Follow a failed lookup](../docs/cookbook.md#keep-context-across-packages)
through three functions. A standard `%w` wrapper preserves the cause and
contributes the text under `via`.

```sh
go run ./examples/layers
```

```json
{"level":"ERROR","msg":"request failed","method":"GET","path":"/users/42","error":{"component":"user-service","op":"getUserProfile","cause":{"via":"profile store","user_id":42,"op":"findUser","cause":"sql: no rows in result set"}}}
```

## validation

[Report three form errors](../docs/cookbook.md#report-independent-failures)
with separate field names. The second record checks that `errors.Is`
can still match each cause.

```sh
go run ./examples/validation
```

```text
{"level":"ERROR","msg":"validation failed","error":{"form":"signup","op":"createAccount","cause":{"0":{"field":"email","op":"checkEmail","cause":"not an address"},"1":{"field":"name","op":"checkName","cause":"must not be empty"},"2":{"field":"age","submitted":12,"op":"checkAge","cause":"must be 18 or older"}}}}
{"level":"INFO","msg":"checks","email_rejected":true,"name_rejected":true,"age_rejected":true}
```

## controlflow

[Decide whether to retry](../docs/cookbook.md#decide-whether-to-retry)
using `errors.Is`. The sample handler then uses `errors.As` to look up
an HTTP status for the final operation.

```sh
go run ./examples/controlflow
```

```text
{"level":"WARN","msg":"retrying","error":{"user_id":42,"attempt":1,"op":"findUser","cause":"database unavailable"}}
{"level":"ERROR","msg":"request failed","status":404,"error":{"user_id":42,"attempt":2,"op":"findUser","cause":"sql: no rows in result set"}}
HTTP 404 Not Found
```

## recovery

[Name two failures in one record](../docs/cookbook.md#name-two-failures-in-one-record)
and check both underlying causes through `errors.Join`.

```sh
go run ./examples/recovery
```

```text
{"level":"ERROR","msg":"save failed","write":{"op":"save","cause":"write rejected"},"rollback":{"op":"undo","cause":"connection lost"}}
write failed: true
connection lost: true
```

## redaction

[Redact a field](../docs/cookbook.md#redact-a-field-in-a-log) in the
handler. Only the second record gives the handler an `email` key.

```sh
go run ./examples/redaction
```

```text
{"level":"ERROR","msg":"signup failed","built_with":"fmt.Errorf","error":"createAccount: address ada@example.com already registered"}
{"level":"ERROR","msg":"signup failed","built_with":"serrors","error":{"email":"sha256:b5fc85e5","op":"createAccount","cause":"address already registered"}}
```

## attrs

[Compare a log, a span and a response](../docs/cookbook.md#limit-a-public-response).
The [filter test](attrs/main_test.go) checks that unexpected paths and
operation names stay out of the response.

```sh
go run ./examples/attrs
```

```text
{"level":"ERROR","msg":"request failed","error":{"component":"user-service","op":"getUserProfile","cause":{"user_id":42,"op":"findUser","cause":"sql: no rows in result set"}}}
span GET /users/42
  component=user-service
  op=getUserProfile
  cause.user_id=42
  cause.op=findUser
  cause.cause=sql: no rows in result set
response {"message":"could not load profile","details":{"cause.op":"findUser","op":"getUserProfile"}}
```
