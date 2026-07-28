package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	var buf bytes.Buffer
	run(&buf)

	const want = `{"level":"ERROR","msg":"signup failed","built_with":"fmt.Errorf","error":"createAccount: address ada@example.com already registered"}
{"level":"ERROR","msg":"signup failed","built_with":"serrors","error":{"email":"sha256:b5fc85e5","op":"createAccount","cause":"address already registered"}}
`
	got := buf.String()
	if got != want {
		t.Errorf("output:\n got %s\nwant %s", got, want)
	}
}

// The point of the example, asserted rather than left to the reader: the
// redactor reaches the address in one record and cannot reach it in the other.
func TestRedactorReachesOnlyTheField(t *testing.T) {
	var buf bytes.Buffer
	run(&buf)

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d records, want 2", len(lines))
	}
	if !strings.Contains(lines[0], email) {
		t.Errorf("formatted record no longer leaks the address, so the example proves nothing:\n%s", lines[0])
	}
	if strings.Contains(lines[1], email) {
		t.Errorf("structured record leaked the address:\n%s", lines[1])
	}
	if !strings.Contains(lines[1], hash(email)) {
		t.Errorf("structured record is missing the hash:\n%s", lines[1])
	}
}
