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
