package main

import (
	"bytes"
	"testing"
)

func TestRun(t *testing.T) {
	var buf bytes.Buffer
	run(&buf)

	const want = `{"level":"ERROR","msg":"validation failed","error":{"form":"signup","op":"createAccount","cause":{"0":{"field":"email","op":"checkEmail","cause":"not an address"},"1":{"field":"name","op":"checkName","cause":"must not be empty"},"2":{"field":"age","submitted":12,"op":"checkAge","cause":"must be 18 or older"}}}}
{"level":"INFO","msg":"checks","email_rejected":true,"name_rejected":true,"age_rejected":true}
`
	if got := buf.String(); got != want {
		t.Errorf("output:\n got %s\nwant %s", got, want)
	}
}
