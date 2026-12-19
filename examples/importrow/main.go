package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/tedla-brandsema/serrors"
)

var errMissingCode = errors.New("missing product code")

func checkRow(row int, code string) error {
	if code == "" {
		return serrors.Wrap("checkRow", errMissingCode, slog.Int("row", row))
	}
	return nil
}

func main() {
	err := checkRow(17, "")
	if err == nil {
		fmt.Println("row accepted")
		return
	}

	fmt.Println(err)
	fmt.Println("matches missing code:", errors.Is(err, errMissingCode))

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{} // omit the timestamp for repeatable output
			}
			return a
		},
	}))
	logger.Error("import stopped", slog.Any("error", err))
}
