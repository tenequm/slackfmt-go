package render

import (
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
	// without a label, plus the <@S..> alias.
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
				`","mention":true,"unverified":false}`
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
