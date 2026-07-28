package main

import (
	"bytes"
	"testing"
)

func TestRun(t *testing.T) {
	var buf bytes.Buffer
	run(&buf)

	const want = `{"level":"ERROR","msg":"request failed","error":{"component":"user-service","op":"getUserProfile","cause":{"user_id":42,"op":"findUser","cause":"sql: no rows in result set"}}}
span GET /users/42
  component=user-service
  op=getUserProfile
  cause.user_id=42
  cause.op=findUser
  cause.cause=sql: no rows in result set
response {"message":"could not load profile","details":{"cause.op":"findUser","cause.user_id":"42","component":"user-service","op":"getUserProfile"}}
`
	if got := buf.String(); got != want {
		t.Errorf("output:\n got %s\nwant %s", got, want)
	}
}
