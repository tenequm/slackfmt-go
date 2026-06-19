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
just install        # builds and installs to ~/.local/bin/slack-format
```

## Usage

Pipe Markdown on stdin; the formatted message lands on your clipboard:

```sh
echo "**bold**, _italic_, \`code\`, [a link](https://example.com)" | slack-format
```

### Mentions

Write mention tokens and they become real, notifying chips on paste:

- `<@U0123456789>` - mention by user ID (label defaults to the ID until Slack renders it)
- `<@U0123456789|@Jane Doe>` - mention with an explicit display label

```sh
printf 'ping <@U0123456789> and <@U0987654321|@Jane Doe>' | slack-format
```

Find a user's ID in Slack: profile -> overflow menu -> *Copy member ID*.

### Supported formatting

Bold, italic, strikethrough, inline code, code blocks, links, bullet/ordered
lists (nested), blockquotes, and headings - standard GitHub-flavored Markdown.

### Flags

- `--stdout` - print the Quill Delta JSON instead of writing the clipboard (debugging)

## Development

```sh
just check    # gofumpt + golangci-lint + tests
just test     # tests with race detector
```

## License

MIT
