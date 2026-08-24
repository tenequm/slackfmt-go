package render

import (
	"errors"
	"strings"
	"testing"
)

func TestConvertInlineFormatting(t *testing.T) {
	r, err := Convert("**bold** and _italic_ and ~~strike~~ and `code`")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"insert":"bold","attributes":{"bold":true}`,
		`"italic":true`,
		`"strike":true`,
		`"code":true`,
	} {
		if !strings.Contains(r.DeltaJSON, want) {
			t.Errorf("delta missing %s\ngot: %s", want, r.DeltaJSON)
		}
	}
}

func TestConvertMention(t *testing.T) {
	r, err := Convert("ping <@U0123456789> and <@U0987654321|@Jane Doe>")
	if err != nil {
		t.Fatal(err)
	}
	const wantMentions = 2
	if r.Mentions != wantMentions {
		t.Fatalf("mentions = %d, want %d", r.Mentions, wantMentions)
	}
	want := `"slackmention":{"id":"U0123456789",` +
		`"label":"@U0123456789","mention":false,"unverified":false}`
	if !strings.Contains(r.DeltaJSON, want) {
		t.Errorf("default-label mention missing\ngot: %s", r.DeltaJSON)
	}
	if !strings.Contains(r.DeltaJSON, `"label":"@Jane Doe"`) {
		t.Errorf("custom-label mention missing\ngot: %s", r.DeltaJSON)
	}
	if !strings.Contains(r.Plain, "@Jane Doe") {
		t.Errorf("plain text missing label: %q", r.Plain)
	}
}

func TestConvertLink(t *testing.T) {
	r, err := Convert("see [docs](https://example.com)")
	if err != nil {
		t.Fatal(err)
	}
	want := `"insert":"docs","attributes":{"link":"https://example.com"}`
	if !strings.Contains(r.DeltaJSON, want) {
		t.Errorf("link op missing\ngot: %s", r.DeltaJSON)
	}
}

func TestConvertList(t *testing.T) {
	r, err := Convert("- one\n- two")
	if err != nil {
		t.Fatal(err)
	}
	const wantBullets = 2
	if strings.Count(r.DeltaJSON, `"list":"bullet"`) != wantBullets {
		t.Errorf("expected %d bullet newlines\ngot: %s", wantBullets, r.DeltaJSON)
	}
}

func TestBlankLineBetweenBlocksPreserved(t *testing.T) {
	r, err := Convert("a\n\nb")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.DeltaJSON, `a\n\nb`) {
		t.Errorf("blank line between blocks not preserved\ngot: %s", r.DeltaJSON)
	}
}

func TestAdjacentBlocksNotSpaced(t *testing.T) {
	r, err := Convert("a\nb")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.DeltaJSON, `a\n\nb`) {
		t.Errorf("soft-wrapped lines should not gain a blank line\ngot: %s", r.DeltaJSON)
	}
}

func TestMentionInCodeNotInjected(t *testing.T) {
	r, err := Convert("`<@U0123456789>`")
	if err != nil {
		t.Fatal(err)
	}
	if r.Mentions != 0 {
		t.Fatalf("mentions = %d, want 0 (code span)", r.Mentions)
	}
}

func TestConvertUsergroupMention(t *testing.T) {
	// All three accepted spellings: Slack's own <!subteam^S..> form with and
	// without a label, plus the <@S..> alias. mention stays false - it is a
	// per-reader highlight flag, not a group marker; see
	// TestOnlyBroadcastsAreHighlighted.
	for _, tc := range []struct{ name, src, wantLabel string }{
		{"canonical with label", "ping <!subteam^S0123456789|@example-team> now", "@example-team"},
		{"canonical bare", "ping <!subteam^S0123456789> now", "@S0123456789"},
		{"alias", "ping <@S0123456789|@example-team> now", "@example-team"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := Convert(tc.src)
			if err != nil {
				t.Fatal(err)
			}
			if r.Mentions != 1 {
				t.Fatalf("mentions = %d, want 1\ngot: %s", r.Mentions, r.DeltaJSON)
			}
			want := `"slackmention":{"id":"S0123456789","label":"` + tc.wantLabel +
				`","mention":false,"unverified":false}`
			if !strings.Contains(r.DeltaJSON, want) {
				t.Errorf("want %s\ngot:  %s", want, r.DeltaJSON)
			}
		})
	}
}

// A usergroup token's content is a valid email autolink, so goldmark would
// strip the angle brackets the token needs if mentions were matched after
// parsing rather than lifted out before it.
func TestUsergroupMentionSurvivesAutolinkParsing(t *testing.T) {
	r, err := Convert("<!subteam^S0123456789|@example-team>")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.DeltaJSON, `"link"`) {
		t.Fatalf("token was parsed as a link\ngot: %s", r.DeltaJSON)
	}
	if r.Mentions != 1 {
		t.Fatalf("mentions = %d, want 1\ngot: %s", r.Mentions, r.DeltaJSON)
	}
}

func TestUsergroupMentionInCodeStaysLiteral(t *testing.T) {
	r, err := Convert("use `<!subteam^S0123456789|@example-team>` to ping them")
	if err != nil {
		t.Fatal(err)
	}
	if r.Mentions != 0 {
		t.Fatalf("mentions = %d, want 0 (code span)", r.Mentions)
	}
	// Asserted on Plain: DeltaJSON HTML-escapes the angle brackets to \u003c/\u003e.
	if !strings.Contains(r.Plain, `<!subteam^S0123456789|@example-team>`) {
		t.Errorf("literal token not restored inside code\ngot: %q", r.Plain)
	}
}

func TestUserMentionIsNotFlaggedAsGroup(t *testing.T) {
	r, err := Convert("<@U0123456789|@Jane Doe>")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.DeltaJSON, `"mention":false`) {
		t.Errorf("user mention should carry mention:false\ngot: %s", r.DeltaJSON)
	}
}

func TestSentinelRunesInInputAreStripped(t *testing.T) {
	r, err := Convert("before 0 after <@U0123456789|@Jane Doe>")
	if err != nil {
		t.Fatal(err)
	}
	if r.Mentions != 1 {
		t.Fatalf("mentions = %d, want 1 - a stray placeholder must not resolve\ngot: %s",
			r.Mentions, r.DeltaJSON)
	}
	if strings.ContainsRune(r.Plain, '') || strings.ContainsRune(r.Plain, '') {
		t.Errorf("placeholder runes leaked into output: %q", r.Plain)
	}
}

func TestPlainTextKeepsLinkHrefs(t *testing.T) {
	r, err := Convert("see [TICKET-123](https://example.com/TICKET-123) for detail")
	if err != nil {
		t.Fatal(err)
	}
	const want = "see TICKET-123 (https://example.com/TICKET-123) for detail"
	if r.Plain != want {
		t.Errorf("plain = %q, want %q", r.Plain, want)
	}
	// The rich flavor must be untouched: only the fallback changes.
	if !strings.Contains(r.DeltaJSON, `{"insert":"TICKET-123","attributes":{"link":"https://example.com/TICKET-123"}}`) {
		t.Errorf("rich delta changed\ngot: %s", r.DeltaJSON)
	}
}

func TestPlainTextDoesNotDuplicateBareURLs(t *testing.T) {
	r, err := Convert("ship it: https://example.com/x")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(r.Plain, "https://example.com/x") != 1 {
		t.Errorf("bare URL duplicated in fallback: %q", r.Plain)
	}
}

func TestConvertChannelMention(t *testing.T) {
	for _, tc := range []struct{ name, src, wantLabel string }{
		{"with label", "see <#C0123456789|#general>", "#general"},
		{"bare", "see <#C0123456789>", "#C0123456789"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := Convert(tc.src)
			if err != nil {
				t.Fatal(err)
			}
			want := `"slackmention":{"id":"C0123456789","label":"` + tc.wantLabel +
				`","mention":false,"unverified":false}`
			if !strings.Contains(r.DeltaJSON, want) {
				t.Errorf("want %s\ngot:  %s", want, r.DeltaJSON)
			}
		})
	}
}

func TestConvertBroadcastMention(t *testing.T) {
	// Broadcasts carry a synthetic BK id and always render highlighted.
	for token, name := range map[string]string{
		"<!here>":     "here",
		"<!channel>":  "channel",
		"<!everyone>": "everyone",
	} {
		r, err := Convert(token)
		if err != nil {
			t.Fatal(err)
		}
		want := `"slackmention":{"id":"BK` + name + `","label":"@` + name +
			`","mention":true,"unverified":false}`
		if !strings.Contains(r.DeltaJSON, want) {
			t.Errorf("%s: want %s\ngot:  %s", token, want, r.DeltaJSON)
		}
	}
}

// mention is a display-highlight flag, not a user-versus-group distinction:
// only broadcasts are reproducible without knowing the reader's highlight words.
func TestOnlyBroadcastsAreHighlighted(t *testing.T) {
	r, err := Convert("<@U0123456789|@Jane> <!subteam^S0123456789|@eng> <#C0123456789|#general>")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(r.DeltaJSON, `"mention":false`); n != 3 {
		t.Errorf(`want 3 "mention":false, got %d\ngot: %s`, n, r.DeltaJSON)
	}
}

func TestWarnsOnMrkdwnAndBareHandles(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"mrkdwn bold", "this is *important* work", "single-asterisk"},
		{"bullet char", "• first item", "bullet character"},
		{"bare handle", "ping @Jane please", "plain text"},
		{"broadcast", "<!here> heads up", "thread composer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := Convert(tc.src)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.Join(r.Warnings, "\n"), tc.want) {
				t.Errorf("want a warning mentioning %q, got %v", tc.want, r.Warnings)
			}
		})
	}
}

func TestNoWarningsOnWellFormedInput(t *testing.T) {
	r, err := Convert("**bold** and `code`\n\n- item\n- item\n\n<@U0123456789|@Jane Doe> see [x](https://e.com)")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Warnings) != 0 {
		t.Errorf("expected no warnings, got %v", r.Warnings)
	}
}

func TestRejectsInputBeyondSlackPasteLimit(t *testing.T) {
	if _, err := Convert(strings.Repeat("x", MaxDeltaLength+1)); !errors.Is(err, ErrTooLong) {
		t.Fatalf("want ErrTooLong, got %v", err)
	}
	if _, err := Convert(strings.Repeat("x", 100)); err != nil {
		t.Fatalf("short input rejected: %v", err)
	}
}

func TestConvertEmoji(t *testing.T) {
	r, err := Convert("ship it :wave:")
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"insert":{"slackemoji":{"text":":wave:"}}}`
	if !strings.Contains(r.DeltaJSON, want) {
		t.Errorf("want %s\ngot:  %s", want, r.DeltaJSON)
	}
	// The plain flavor keeps the shortcode; Slack converts it on send.
	if r.Plain != "ship it :wave:" {
		t.Errorf("plain = %q", r.Plain)
	}
}

// Slack stores a skin-tone modifier inside the same embed string.
func TestConvertEmojiWithSkinTone(t *testing.T) {
	r, err := Convert(":thumbsup::skin-tone-3: nice")
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"insert":{"slackemoji":{"text":":thumbsup::skin-tone-3:"}}}`
	if !strings.Contains(r.DeltaJSON, want) {
		t.Errorf("want %s\ngot:  %s", want, r.DeltaJSON)
	}
}

// Colon-delimited runs that are not shortcodes must survive untouched.
func TestEmojiPatternIgnoresColonRuns(t *testing.T) {
	for _, src := range []string{
		"meeting at 12:30:45 today",
		"ratio:2:1 holds",
		"slice a[1:2] and b[3:4]",
		"http://example.com:8080/path",
		"key:value:pair",
		"UPPER:CASE: not emoji",
	} {
		r, err := Convert(src)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(r.DeltaJSON, "slackemoji") {
			t.Errorf("%q was converted to an emoji embed\ngot: %s", src, r.DeltaJSON)
		}
		if r.Plain != src {
			t.Errorf("plain = %q, want %q", r.Plain, src)
		}
	}
}

func TestEmojiInCodeStaysLiteral(t *testing.T) {
	r, err := Convert("type `:wave:` to wave")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.DeltaJSON, "slackemoji") {
		t.Errorf("emoji converted inside a code span\ngot: %s", r.DeltaJSON)
	}
	if !strings.Contains(r.Plain, ":wave:") {
		t.Errorf("literal shortcode not restored: %q", r.Plain)
	}
}

// An embed must not be merged into an adjacent text op by compact().
func TestEmojiOpsAreNotMergedWithText(t *testing.T) {
	r, err := Convert("a :wave: b :tada: c")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(r.DeltaJSON, "slackemoji"); n != 2 {
		t.Errorf("want 2 embeds, got %d\ngot: %s", n, r.DeltaJSON)
	}
	if r.Plain != "a :wave: b :tada: c" {
		t.Errorf("plain = %q", r.Plain)
	}
}

func TestEmojiAlongsideMentionsAndFormatting(t *testing.T) {
	r, err := Convert("**ship** :tada: <@U0123456789|@Jane Doe>")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"bold":true`, "slackemoji", `"id":"U0123456789"`} {
		if !strings.Contains(r.DeltaJSON, want) {
			t.Errorf("missing %s\ngot: %s", want, r.DeltaJSON)
		}
	}
}

// Quill counts an embed as one unit, which is what Slack's paste ceiling uses.
func TestEmbedsCountAsOneTowardTheLengthLimit(t *testing.T) {
	if _, err := Convert(strings.Repeat(":wave:", 4000)); err != nil {
		t.Fatalf("4000 embeds should be well under the limit, got %v", err)
	}
}
