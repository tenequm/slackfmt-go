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
