package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/tenequm/slackfmt-go/internal/clipboard"
	"github.com/tenequm/slackfmt-go/internal/render"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "slack-format:", err)
		os.Exit(1)
	}
}

func run() error {
	stdout := flag.Bool("stdout", false, "print the Quill Delta JSON instead of writing the clipboard")
	flag.Parse()

	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		return fmt.Errorf("read stdin: %w", err)
	}

	result, err := render.Convert(string(input))
	if err != nil {
		return fmt.Errorf("convert: %w", err)
	}

	if *stdout {
		fmt.Println(result.DeltaJSON)
		return nil
	}

	if err := clipboard.Write(result.Plain, result.DeltaJSON); err != nil {
		return fmt.Errorf("write clipboard: %w", err)
	}
	fmt.Printf("Copied (%d mention(s)).\n", result.Mentions)
	return nil
}
