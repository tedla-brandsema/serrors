package main

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/tedla-brandsema/serrors"
)

func TestCheckRow(t *testing.T) {
	if err := checkRow(17, "P-100"); err != nil {
		t.Fatalf("valid row rejected: %v", err)
	}
	for _, row := range []int{17, 23} {
		err := checkRow(row, "")
		if !errors.Is(err, errMissingCode) || err.Error() != "checkRow: missing product code" {
			t.Fatalf("unexpected error for row %d: %v", row, err)
		}
		fields := serrors.Attrs(err)
		if len(fields) != 3 || !fields[0].Equal(slog.Int("row", row)) {
			t.Fatalf("expected a numeric row %d in %v", row, fields)
		}
	}
}
