package main

import (
	"bytes"
	"testing"
)

func TestRun(t *testing.T) {
	var buf bytes.Buffer
	run(&buf)

	const want = `{"level":"ERROR","msg":"request failed","method":"GET","path":"/users/42","error":{"component":"user-service","op":"getUserProfile","cause":{"via":"profile store","user_id":42,"op":"findUser","cause":"sql: no rows in result set"}}}
`
	if got := buf.String(); got != want {
		t.Errorf("output:\n got %s\nwant %s", got, want)
	}
}
