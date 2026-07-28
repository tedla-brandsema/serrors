// Command redaction shows what a formatted message costs you.
//
// The same failure is built twice. Once with fmt.Errorf, where the address is
// formatted into the message, and once with serrors, where it is an attribute.
// The handler is given a ReplaceAttr that hashes anything keyed "email",
// centrally, for every record the process emits.
//
// It works on the second record and cannot work on the first. Once a value is
// inside a message string, nothing downstream can find it again without
// guessing at its shape with a regular expression, and a redactor that guesses
// is a redactor that misses. A field has a key, and a key can be matched.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/tedla-brandsema/serrors"
)

const email = "ada@example.com"

var errAlreadyRegistered = errors.New("address already registered")

// theFormattedWay puts the address in the message, which is what fmt.Errorf is
// for and what most Go code does.
func theFormattedWay() error {
	return fmt.Errorf("createAccount: address %s already registered", email)
}

// theStructuredWay puts the address in an attribute and leaves the message
// saying only what went wrong.
func theStructuredWay() error {
	return serrors.Wrap("createAccount", errAlreadyRegistered,
		slog.String("email", email))
}

// hash stands in for whatever your compliance rules call for: a hash here, a
// constant "[redacted]" elsewhere, dropping the attribute entirely if the rule
// is that it must never leave the process.
func hash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:4])
}

func run(w io.Writer) {
	logger := slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{} // drop the timestamp so the output is stable
			}
			// One rule, applied to every attribute at every depth of every
			// record, without any part of the program having to remember.
			if a.Key == "email" {
				return slog.String(a.Key, hash(a.Value.String()))
			}
			return a
		},
	}))

	logger.Error("signup failed",
		slog.String("built_with", "fmt.Errorf"),
		slog.Any("error", serrors.Value(theFormattedWay())),
	)

	logger.Error("signup failed",
		slog.String("built_with", "serrors"),
		slog.Any("error", serrors.Value(theStructuredWay())),
	)
}

func main() {
	run(os.Stdout)
}
