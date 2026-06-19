# slackfmt-go

A macOS CLI that converts GitHub-flavored Markdown into Slack's internal
rich-text clipboard format (Quill `slack/texty` Delta inside Chromium
`org.chromium.web-custom-data`), so a paste into Slack preserves formatting
**and** resolves `<@USERID>` mention tokens into real chips.

## Hard rules

- **NO KLUDGES.** Never silence a linter or a failing check to make it pass.
  No `//nolint`, no `_ =` to swallow a flagged error, no commenting-out, no
  weakening a test to match buggy output. Fix the root cause. If a finding is
  genuinely wrong for this codebase, change the rule's policy in
  `.golangci.yml` with a one-line justification - configuration is the only
  sanctioned place to override a linter, and it must be reasoned, not reflexive.
- **No sensitive or personal data anywhere in this repo.** Examples, tests,
  fixtures, and docs use generic placeholders only (e.g. `U0123456789`,
  `@Jane Doe`). No real user IDs, names, workspaces, or org references.
- Follow the go-dev stack: gofumpt formatting, golangci-lint v2 gate,
  gotestsum, `just check` before every commit.
- cgo is required (AppKit pasteboard); builds need `CGO_ENABLED=1` and the
  macOS toolchain. Keep the Objective-C in `internal/clipboard/pasteboard.m`.

## Layout

- `cmd/slack-format` - thin entrypoint (stdin -> clipboard, `--stdout` to dump Delta)
- `internal/render` - Markdown -> Quill Delta + plain-text fallback + mention injection
- `internal/clipboard` - Chromium pickle packing + NSPasteboard write
