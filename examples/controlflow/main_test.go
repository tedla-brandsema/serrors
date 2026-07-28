package main

import (
	"bytes"
	"testing"
)

func TestRun(t *testing.T) {
	var buf bytes.Buffer
	run(&buf)

	const want = `{"level":"WARN","msg":"retrying","error":{"user_id":42,"attempt":1,"op":"findUser","cause":"database unavailable"}}
{"level":"ERROR","msg":"request failed","status":404,"error":{"user_id":42,"attempt":2,"op":"findUser","cause":"sql: no rows in result set"}}
HTTP 404 Not Found
`
	if got := buf.String(); got != want {
		t.Errorf("output:\n got %s\nwant %s", got, want)
	}
}
