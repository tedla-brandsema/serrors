# Quickstart

Find the row that stopped a product import while keeping the original
Go error available to the code that handles the failure.

## Introduction

A supplier sends a list of products. Every row needs a product code
so the importer knows which item to update. Row 17 has an empty code.
The importer stops rather than risk changing the wrong item.

The person correcting the list needs the row number. The program
needs to recognise a missing code even if the row number changes.
You could put the number in a message, but then a tool looking for
failures on that row would have to extract it from the text.

Here the function that checks a row attaches its number to the error
as an integer. The caller can still recognise the cause and decide
when to log it. You'll see the same failure as a short message, a
test for the cause and a JSON record.

### Prerequisites

You'll need a plain-text editor, [Go 1.21 or newer](https://go.dev/doc/install)
and internet access to download the library. It helps to know how
Go functions return errors. The example runs locally on Windows,
macOS and Linux. It supplies one row in memory and prints to the
terminal. You don't need a spreadsheet, database or logging service.

#### Prepare a working folder

1. Create an empty folder called `serrors-demo` in your file manager.
   For a cookbook recipe, use a fresh folder for that recipe instead.
2. Open a terminal in the folder.

   - **Windows**. Open the folder in File Explorer. Click the address
     bar, type `powershell` and press Enter.
   - **macOS**. Press Command-Space, type `Terminal` and press Return.
     Type `cd` and a space, drag the folder from Finder into Terminal
     and press Return.
   - **Linux**. Right-click the background of the folder and choose
     **Open in Terminal**. If that option is missing, open Terminal,
     type `cd` and a space, drag the folder into Terminal and press Enter.

3. Run each line below in that terminal.

```sh
pwd
ls
go version
```

Check that `pwd` ends in your new folder's name and `ls` shows no
files. If you're in an existing project, open the new folder again
before continuing. If `go` is missing or the version is older than
`go1.21`, [install Go](https://go.dev/doc/install), reopen the terminal
in this folder and repeat the checks.

#### Add serrors to your program

Create a Go module to record the dependency, then add the published library.

```sh
go mod init example.com/serrors-demo
go get github.com/tedla-brandsema/serrors@v0.2.0
ls
```

Check for `go.mod` and `go.sum`. If the download fails, check your
connection and repeat the `go get` command. If you came from a
[cookbook recipe](cookbook.md#find-an-example), return to it now.

## Keep the context where it is known

`errMissingCode` is a **sentinel**, an error value the caller can
recognise with `errors.Is`. Every row with a missing code has that
same cause. What varies is the row number.

`serrors.Wrap` adds the operation name `checkRow` and the number
from `slog.Int`. It returns an error without logging anything.
`checkRow` only calls it on failure because wrapping even a nil
cause creates a non-nil error.

## Run the example

**Step 1.** Copy the complete program below into a plain-text editor
and save it as `main.go` beside `go.mod`. The logger uses Go's
standard `log/slog` package. The `ReplaceAttr` function removes the
timestamp so you can compare your output exactly.

<!-- importrow -->
```go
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
```
<!-- end -->

**Step 2.** In your terminal, check the filename and run the program.

```sh
ls
go run main.go
```

If Go can't find the file, check `pwd` and `ls`. Make sure `main.go`
is in the same folder as `go.mod`. If the editor added `.txt`, rename
`main.go.txt` to `main.go` and repeat the command.

## Read the record

<!-- importrow-output -->
```text
checkRow: missing product code
matches missing code: true
{"level":"ERROR","msg":"import stopped","error":{"row":17,"op":"checkRow","cause":"missing product code"}}
```
<!-- end -->

The program deliberately rejects a row. Seeing `ERROR` here means
the exercise worked.

1. `fmt.Println(err)` prints the operation and cause. The row number
   stays out of the message.
2. `true` means `errors.Is` found the original sentinel through the
   wrapper. The caller can act on that cause without comparing strings.
3. The last line is the only log record. Look for `"row":17` inside
   `"error"`. The number has no quotation marks because it is still
   an integer. The caller supplied the name `error` and the message
   `import stopped`. Passing the error directly works because `Wrap`
   returned a type that `slog` knows how to render.

## Try changing the input

Which lines should change if the same mistake occurs on another row?

1. In `main.go`, change `checkRow(17, "")` to `checkRow(23, "")`.
   Save and run `go run main.go` again. Only the JSON line changes.
   It now contains `"row":23`. If you still see 17, check that you
   saved the file in the folder shown by `pwd`.
2. Supply a product code by changing the call to `checkRow(23, "P-100")`.
   Save and run again. The only output is `row accepted`. The check
   returned nil, so the caller had no failure to log.

You can remove the demo folder when you're finished. Go keeps its
downloaded modules for reuse.

## Try changing the wrapper

In this program the caller receives a structured error directly.
In a larger program, another package may wrap it first.
[Follow a failed lookup through three functions](cookbook.md#keep-context-across-packages)
and change one formatting verb to see which details survive.
