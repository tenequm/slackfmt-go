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
- `<@S0123456789|@example-team>` - accepted alias, for symmetry with the user form.

**Channels:** `<#C0123456789|#general>`

**Broadcasts:** `<!here>`, `<!channel>`, `<!everyone>`

```sh
printf 'ping <@U0123456789|@Jane Doe> and <!subteam^S0987654321|@example-team> in <#C0123456789|#general>' | slackfmt-go
```

Always pass the label; without one the chip falls back to the raw ID.

Mention tokens inside code spans and code blocks are left as literal text, so
documenting the syntax never fires a real ping.

Find an ID in Slack: a person's via profile -> overflow menu -> *Copy member ID*;
a channel's from the bottom of its About tab; a group's by copying a message
that mentions it and running `slackfmt-go --inspect`.

### What Slack does with these

Two details are worth knowing, because they surprise people:

- **Slack silently drops a chip whose ID it cannot resolve locally.** On paste
  it checks every ID against the client's *local* store without fetching, so a
  perfectly valid ID for a user that client has not loaded pastes as plain
  text. The text survives; the chip does not.
- **Broadcasts do not survive a thread composer.** `@here` / `@channel` /
  `@everyone` are stripped when pasted into a thread reply and only work in a
  channel's main composer. `slackfmt-go` warns when you use one.

The `mention` and `unverified` fields in the emitted entity are display flags
Slack computes per reader; neither survives sending, where only the ID matters.

### Warnings

Input that converts cleanly but would paste wrongly is reported on stderr
without failing the run:

- `*single asterisks*` - Slack mrkdwn bold, but GFM *italic*, so it silently
  pastes as the wrong style
- literal `•` bullets, which do not become a real list
- `@name` written as prose, which pastes as inert text
- broadcasts, per the thread-composer note above

Input beyond Slack's 50,000-character paste ceiling is rejected outright,
since Slack would cancel the paste and insert nothing.

### Emoji

`:shortcode:` becomes a real Slack emoji embed, with skin-tone modifiers kept
on the same emoji (`:thumbsup::skin-tone-3:`).

The pattern is deliberately narrow, and every candidate must be delimited by
something other than an alphanumeric or a colon, so ordinary colon-delimited
text is left alone: `12:30:45`, `ratio:2:1`, `a[1:2]`, `host:8080` and
`key:value:pair` all pass through untouched. Shortcodes inside code spans stay
literal.

### Supported formatting

Bold, italic, strikethrough, inline code, code blocks, links, bullet/ordered
lists (nested), blockquotes, and headings - standard GitHub-flavored Markdown -
plus the mention and emoji tokens above.

### Flags

- `--stdout` - print the Quill Delta JSON instead of writing the clipboard (debugging)
- `--inspect` - print the Slack Delta currently *on* the clipboard and exit
- `--quiet` - suppress the success line; warnings and errors still print

`--inspect` reads the payload back out, which is the way to check what was
written and to learn how Slack encodes something: copy a message out of Slack,
run `slackfmt-go --inspect`, and read the Delta it produced.

Every write is read back before the success line is printed, so
`Copied and verified on the clipboard` is a checked statement rather than a
claim. The rich flavor is destroyed by any intervening clipboard write - a
non-zero exit means the payload is no longer there and the paste would land as
plain text.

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
