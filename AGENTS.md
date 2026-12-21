# slackfmt-go

A macOS CLI that converts GitHub-flavored Markdown into Slack's internal
rich-text clipboard format (Quill `slack/texty` Delta inside Chromium
`org.chromium.web-custom-data`), so a paste into Slack preserves formatting
**and** resolves `<@USERID>` / `<!subteam^GROUPID>` mention tokens into real chips.

## Hard rules

- **NO KLUDGES.** Never silence a linter or a failing check to make it pass.
  No `//nolint`, no `_ =` to swallow a flagged error, no commenting-out, no
  weakening a test to match buggy output. Fix the root cause. If a finding is
  genuinely wrong for this codebase, change the rule's policy in
  `.golangci.yml` with a one-line justification - configuration is the only
  sanctioned place to override a linter, and it must be reasoned, not reflexive.
- **No sensitive or personal data anywhere in this repo.** Examples, tests,
  fixtures, and docs use generic placeholders only (`U0123456789`, `@Jane Doe`,
  `@example-team`, `#general`, `TICKET-123`). No real user IDs, names,
  workspaces, or org references. `scripts/check-private-data.sh` enforces this
  from the pre-commit hook, `just check`, and CI; add new placeholders to its
  allowlist rather than working around it. `betterleaks` runs alongside it for
  credentials and tokens, which that script does not look for
  (`brew install betterleaks`). It is the maintained successor to gitleaks,
  which its own author has frozen to security patches only.
- Follow the go-dev stack: gofumpt formatting, golangci-lint v2 gate,
  gotestsum, `just check` before every commit.
- cgo is required (AppKit pasteboard); builds need `CGO_ENABLED=1` and the
  macOS toolchain. Keep the Objective-C in `internal/clipboard/pasteboard.m`.
- Local tooling: `brew install lefthook betterleaks`, then `just hooks`. Both
  must be real binaries - a missing `lefthook` makes the generated hook print a
  notice and let the commit through, so the leak checks are silently off. CI
  runs the same checks, which is the backstop for exactly that.
- Betterleaks must be v2. v2 dropped `git --staged`, so the hook pipes
  `git diff --cached` into `betterleaks stdin --git-diff`. Every scan passes
  `--validate=false --analyze=false` so a `BETTERLEAKS_VALIDATE` or
  `BETTERLEAKS_ANALYZE` in the environment cannot send a found credential to
  its provider. CI pins the release binary by version and SHA256 in
  `.github/workflows/ci.yml`; bump both together. `go run ...@latest` would stay
  on v1, because v2 lives at module path `/v2`.

## Layout

- `cmd/slackfmt-go` - thin entrypoint (stdin -> clipboard; `--stdout` dumps the
  Delta it would write, `--inspect` dumps the Delta already on the clipboard)
- `internal/render` - Markdown -> Quill Delta + plain-text fallback + mentions
- `internal/clipboard` - Chromium pickle pack/unpack + NSPasteboard read/write

## Tokens

`Op.Insert` is `any`, not `string`: Slack models emoji as embed objects
(`{"slackemoji":{"text":":wave:"}}`) rather than characters. Anything walking
ops must go through `Op.text()` and handle the embed case - `compact` must not
merge across one, `plain` spells it, and `deltaLength` counts it as 1.

Mentions and emoji share one extraction pass and one sentinel index space; add
new token kinds there rather than inventing a second mechanism.

## Mentions

Tokens are lifted out of the source *before* goldmark parses it and restored
afterwards. This is load-bearing, not incidental: the content of
`<!subteam^S123|@example-team>` is a valid email autolink, so parsing first would
strip the angle brackets the token depends on. Do not move mention handling
back to a post-parse pass over the ops.

`mention` is **not** a user-versus-group distinction. Slack computes it as a
display highlight relative to whoever is copying: true for broadcast keywords,
or when the token is in that reader's highlight-words list. We can only
reproduce the broadcast case, so `mention` is true for `BK*` ids and false for
everything else. Neither `mention` nor `unverified` survives sending - the
message is serialized as `<@ID|label>` and only the id matters.

Entity ids classify by shape, as they do in Slack: `U`/`W` person, `S` group,
`C`/`G`/`D`/`Z` channel, `BK*` broadcast. Verify against a real payload with
`--inspect` before changing anything about the entity shape - two samples are
not a rule, which is how the `mention` field was first got wrong here.
