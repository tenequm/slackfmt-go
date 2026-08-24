# slackfmt-go

A macOS CLI that turns Markdown into Slack's native rich-text clipboard format,
so pasting into Slack preserves formatting **and** resolves `@mentions` into real
chips - which plain Markdown paste and HTML-based formatters cannot do.

Slack's compose box is a Quill editor. On paste it reads a `slack/texty` Quill
Delta hidden inside the Chromium `org.chromium.web-custom-data` clipboard type.
`slackfmt-go` builds that Delta - including real `slackmention` entities keyed by
user ID - and writes it to the macOS pasteboard via AppKit.

## Install

Requires Go 1.25+, a macOS toolchain (cgo/AppKit), and [`just`](https://github.com/casey/just).

```sh
git clone https://github.com/tenequm/slackfmt-go
cd slackfmt-go
just install        # builds and installs to ~/.local/bin/slackfmt-go
```

## Usage

Pipe Markdown on stdin; the formatted message lands on your clipboard:

```sh
echo "**bold**, _italic_, \`code\`, [a link](https://example.com)" | slackfmt-go
```

### Mentions

Write mention tokens and they become real, notifying chips on paste.

**People:**

- `<@U0123456789|@Jane Doe>` - **preferred.** The label is what the chip displays.
- `<@U0123456789>` - works, but the chip is labelled with the raw ID, because
  the clipboard payload carries no name for Slack to render.

**User groups:**

- `<!subteam^S0123456789|@example-team>` - Slack's own syntax, and the preferred form.
- `<!subteam^S0123456789>` - label falls back to the raw ID, as above.
- `<@S0123456789|@example-team>` - accepted alias, for symmetry with the user form.

```sh
printf 'ping <@U0123456789|@Jane Doe> and <!subteam^S0987654321|@example-team>' | slackfmt-go
```

Always pass the label. Groups are emitted with `mention: true` and users with
`mention: false`, matching what Slack itself puts on the clipboard.

Mention tokens inside code spans and code blocks are left as literal text, so
documenting the syntax never fires a real ping.

Find an ID in Slack: a person's via profile -> overflow menu -> *Copy member ID*;
a group's via the group's page URL, or by copying a message that mentions it and
running `slackfmt-go --inspect`.

### Supported formatting

Bold, italic, strikethrough, inline code, code blocks, links, bullet/ordered
lists (nested), blockquotes, and headings - standard GitHub-flavored Markdown.

### Flags

- `--stdout` - print the Quill Delta JSON instead of writing the clipboard (debugging)
- `--inspect` - print the Slack Delta currently *on* the clipboard and exit

`--inspect` reads the payload back out, which is the way to check what was
written and to learn how Slack encodes something: copy a message out of Slack,
run `slackfmt-go --inspect`, and read the Delta it produced.

## Development

```sh
just check    # gofumpt + golangci-lint + tests
just test     # tests with race detector
```

## Credits

The `slack/texty` clipboard approach and the Markdown -> Quill Delta mapping were
figured out by [Caue Thenorio](https://github.com/cauethenorio) in
[slackfmt](https://github.com/cauethenorio/slackfmt) (TypeScript/Rust, MIT).
slackfmt-go is an independent Go reimplementation of that idea, adding native
`<@USERID>` mention entities and writing the macOS pasteboard directly via AppKit.

## License

MIT
