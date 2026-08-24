package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/tenequm/slackfmt-go/internal/clipboard"
	"github.com/tenequm/slackfmt-go/internal/render"
)

// errClobbered reports a clipboard that no longer holds what was just written,
// which in practice means another process wrote to it in between.
var errClobbered = errors.New("clipboard does not hold what was just written - " +
	"something else wrote to the clipboard in between")

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "slackfmt-go:", err)
		os.Exit(1)
	}
}

func run() error {
	stdout := flag.Bool("stdout", false, "print the Quill Delta JSON instead of writing the clipboard")
	inspect := flag.Bool("inspect", false, "print the Slack Delta currently on the clipboard and exit")
	quiet := flag.Bool("quiet", false, "suppress the success line; warnings and errors still print")
	flag.Parse()

	if *inspect {
		delta, err := clipboard.Read()
		if err != nil {
			return fmt.Errorf("read clipboard: %w", err)
		}
		fmt.Println(delta)
		return nil
	}

	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		return fmt.Errorf("read stdin: %w", err)
	}

	result, err := render.Convert(string(input))
	if err != nil {
		return fmt.Errorf("convert: %w", err)
	}
	for _, w := range result.Warnings {
		fmt.Fprintln(os.Stderr, "warning:", w)
	}

	if *stdout {
		fmt.Println(result.DeltaJSON)
		return nil
	}

	if err := clipboard.Write(result.Plain, result.DeltaJSON); err != nil {
		return fmt.Errorf("write clipboard: %w", err)
	}
	if err := verify(result.DeltaJSON); err != nil {
		return err
	}
	if !*quiet {
		fmt.Printf("Copied and verified on the clipboard (%d mention(s)).\n", result.Mentions)
	}
	return nil
}

// verify reads the pasteboard back. The rich flavor is silently lost to any
// intervening clipboard write, so a write that is not read back is only a
// claim - and a caller acting on that claim pastes plain text without knowing.
func verify(want string) error {
	got, err := clipboard.Read()
	if errors.Is(err, clipboard.ErrNoSlackData) {
		return fmt.Errorf("%w: no Slack data on it at all", errClobbered)
	}
	if err != nil {
		return fmt.Errorf("verify clipboard: %w", err)
	}
	if got != want {
		return fmt.Errorf("%w: contents differ", errClobbered)
	}
	return nil
}
