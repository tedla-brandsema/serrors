// Command validation shows lateral errors: several independent failures that
// happened at the same level rather than one below another.
//
// Validating a form does not have one failure to report. Every field that is
// wrong is wrong for its own reason, and a caller who is told about the first
// one has to submit again to discover the second. errors.Join collects them,
// and serrors renders each branch under its own index, so every failure keeps
// the field it is about instead of overwriting its siblings.
package main

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/tedla-brandsema/serrors"
)

// Sentinels, so a caller can still ask errors.Is about any single failure even
// though several are being reported at once.
var (
	errNotAnAddress = errors.New("not an address")
	errEmpty        = errors.New("must not be empty")
	errTooYoung     = errors.New("must be 18 or older")
)

type signup struct {
	Email string
	Name  string
	Age   int
}

// validate returns every failure it found, not the first one.
func validate(s signup) error {
	var errs []error

	if !strings.Contains(s.Email, "@") {
		errs = append(errs, serrors.Wrap("checkEmail", errNotAnAddress,
			slog.String("field", "email")))
	}
	if s.Name == "" {
		errs = append(errs, serrors.Wrap("checkName", errEmpty,
			slog.String("field", "name")))
	}
	if s.Age < 18 {
		errs = append(errs, serrors.Wrap("checkAge", errTooYoung,
			slog.String("field", "age"), slog.Int("submitted", s.Age)))
	}

	// Join returns nil when errs is empty, which is exactly the wanted result.
	return errors.Join(errs...)
}

func run(w io.Writer) {
	logger := slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{} // drop the timestamp so the output is stable
			}
			return a
		},
	}))

	form := signup{Email: "ada", Name: "", Age: 12}

	if err := validate(form); err != nil {
		// One wrap names the operation the whole batch belongs to. The branches
		// underneath stay lateral.
		err = serrors.Wrap("createAccount", err, slog.String("form", "signup"))

		logger.Error("validation failed", slog.Any("error", serrors.Value(err)))

		// Every branch is still individually answerable.
		logger.Info("checks",
			slog.Bool("email_rejected", errors.Is(err, errNotAnAddress)),
			slog.Bool("name_rejected", errors.Is(err, errEmpty)),
			slog.Bool("age_rejected", errors.Is(err, errTooYoung)),
		)
	}
}

func main() {
	run(os.Stdout)
}
