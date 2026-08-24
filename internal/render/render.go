// Package render converts GitHub-flavored Markdown into Slack's internal
// rich-text clipboard representation: a Quill "slack/texty" Delta plus a
// plain-text fallback. Mention tokens written as <@USERID> or <@USERID|@Label>
// become real Slack mention entities so they resolve to chips on paste.
package render

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// Op is a single Quill Delta operation.
type Op struct {
	Insert     string         `json:"insert"`
	Attributes map[string]any `json:"attributes,omitempty"`
}

// Result holds everything needed to populate the clipboard.
type Result struct {
	DeltaJSON string
	Plain     string
	Mentions  int
	// Warnings describe input that will paste in a way the author probably did
	// not intend. They never stop a conversion.
	Warnings []string
}

// MaxDeltaLength is the paste ceiling Slack's composer enforces; beyond it the
// paste is cancelled outright and nothing is inserted.
const MaxDeltaLength = 50_000

// ErrTooLong reports input Slack's composer would refuse to paste.
var ErrTooLong = errors.New("input exceeds Slack's paste limit")

const indentKey = "indent"

// mentionRe matches every mention token this tool accepts:
//
//	<@U0123456789|@Jane Doe>          a person (also W ids)
//	<!subteam^S0123456789|@example-team>  a user group, Slack's own spelling
//	<@S0123456789|@example-team>          the same group, lenient alias
//	<#C0123456789|#general>               a channel
//	<!here> <!channel> <!everyone>    a broadcast
var mentionRe = regexp.MustCompile(
	`<(?:@([UWS][A-Z0-9]+)|!subteam\^(S[A-Z0-9]+)|#([CGDZ][A-Z0-9]+)|!(here|channel|everyone))(?:\|([^>]*))?>`,
)

// Mentions are lifted out of the source before Markdown parsing and put back
// afterwards, because goldmark would otherwise consume some of them: the
// content of <!subteam^S123|@example-team> is a valid email autolink, so the
// angle brackets the token needs would be stripped before it could be matched.
// The placeholder is a private-use rune pair, which no Markdown construct
// treats as anything but ordinary text.
const (
	sentinelOpen  = '\uE000'
	sentinelClose = '\uE001'
)

var sentinelRe = regexp.MustCompile(string(sentinelOpen) + `(\d+)` + string(sentinelClose))

// mention is one extracted token: the entity to emit, plus the literal source
// text to restore verbatim when it turns out to sit inside code.
type mention struct {
	raw       string
	id        string
	label     string
	broadcast bool
}

// attrs builds the slackmention entity. Slack computes the `mention` field as
// a *display highlight* relative to whoever is copying - true for broadcast
// keywords, or when the token appears in that reader's highlight-words list -
// so it is not a user-versus-group distinction. Neither `mention` nor
// `unverified` survives sending: the message is serialized as <@ID|label> and
// only the id matters. Broadcasts are the one case we can reproduce exactly.
func (m mention) attrs() map[string]any {
	return map[string]any{"slackmention": map[string]any{
		"id": m.id, "label": m.label, "mention": m.broadcast, "unverified": false,
	}}
}

// extractMentions swaps every mention token for a placeholder and returns the
// rewritten source alongside the tokens, in order.
func extractMentions(src string) (string, []mention) {
	src = strings.Map(func(r rune) rune {
		if r == sentinelOpen || r == sentinelClose {
			return -1
		}
		return r
	}, src)

	var found []mention
	rewritten := mentionRe.ReplaceAllStringFunc(src, func(tok string) string {
		found = append(found, resolveMention(mentionRe.FindStringSubmatch(tok), tok))
		return fmt.Sprintf("%c%d%c", sentinelOpen, len(found)-1, sentinelClose)
	})
	return rewritten, found
}

// resolveMention turns one regex match into the entity Slack expects. The id
// shape is what Slack itself classifies on: U/W a person, S a group, C/G/D/Z a
// channel; broadcasts carry a synthetic "BK"-prefixed id.
func resolveMention(m []string, raw string) mention {
	user, group, channel, broadcast, label := m[1], m[2], m[3], m[4], m[5]

	switch {
	case broadcast != "":
		// @here / @channel / @everyone: id is BK+keyword and the chip always
		// renders highlighted, matching what Slack writes for these.
		return mention{raw: raw, id: "BK" + broadcast, label: "@" + broadcast, broadcast: true}
	case channel != "":
		if label == "" {
			label = "#" + channel
		}
		return mention{raw: raw, id: channel, label: label}
	default:
		id := user
		if id == "" {
			id = group
		}
		if label == "" {
			label = "@" + id
		}
		return mention{raw: raw, id: id, label: label}
	}
}

type builder struct {
	src []byte
	ops []Op
}

// Convert renders Markdown into a Slack Delta result.
func Convert(markdown string) (Result, error) {
	stripped, mentions := extractMentions(markdown)
	src := []byte(stripped)
	md := goldmark.New(goldmark.WithExtensions(extension.GFM))
	doc := md.Parser().Parse(text.NewReader(src))

	b := &builder{src: src}
	prevStop := -1
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if start, stop, ok := blockBounds(n); ok {
			// A blank line in the source (>=2 newlines between blocks) becomes
			// a blank line in Slack, so sections stay visually separated.
			if prevStop >= 0 && prevStop <= start &&
				bytes.Count(src[prevStop:start], []byte{'\n'}) >= 2 {
				b.newline(nil)
			}
			prevStop = stop
		}
		b.block(n, nil)
	}

	ops := restoreMentions(compact(b.ops), mentions)
	count := 0
	for _, op := range ops {
		if op.Attributes != nil {
			if _, ok := op.Attributes["slackmention"]; ok {
				count++
			}
		}
	}
	ops = compact(ops)

	data, err := json.Marshal(struct {
		Ops []Op `json:"ops"`
	}{ops})
	if err != nil {
		return Result{}, fmt.Errorf("marshal delta: %w", err)
	}
	if n := deltaLength(ops); n > MaxDeltaLength {
		return Result{}, fmt.Errorf("%w: %d characters, limit %d", ErrTooLong, n, MaxDeltaLength)
	}
	return Result{
		DeltaJSON: string(data),
		Plain:     plain(ops),
		Mentions:  count,
		Warnings:  lintSource(stripped, mentions),
	}, nil
}

// blockBounds returns the source byte range a block spans, descending into
// children for container blocks (lists, blockquotes) that hold no lines of
// their own. Used to detect blank-line gaps between top-level blocks.
func blockBounds(n ast.Node) (int, int, bool) {
	if lines := n.Lines(); lines != nil && lines.Len() > 0 {
		return lines.At(0).Start, lines.At(lines.Len() - 1).Stop, true
	}
	start, stop, found := math.MaxInt, -1, false
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		cs, ce, cok := blockBounds(c)
		if !cok {
			continue
		}
		found = true
		start = min(start, cs)
		stop = max(stop, ce)
	}
	return start, stop, found
}

func (b *builder) push(insert string, attrs map[string]any) {
	if insert == "" {
		return
	}
	b.ops = append(b.ops, Op{Insert: insert, Attributes: nonEmpty(attrs)})
}

func (b *builder) newline(blockAttrs map[string]any) {
	b.ops = append(b.ops, Op{Insert: "\n", Attributes: nonEmpty(blockAttrs)})
}

func (b *builder) block(n ast.Node, blockAttrs map[string]any) {
	switch node := n.(type) {
	case *ast.Paragraph, *ast.TextBlock:
		b.inlineChildren(n, nil, blockAttrs)
		b.newline(blockAttrs)
	case *ast.Heading:
		b.inlineChildren(n, nil, blockAttrs)
		b.newline(map[string]any{"header": node.Level})
	case *ast.Blockquote:
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			b.block(c, map[string]any{"blockquote": true})
		}
	case *ast.List:
		listType := "bullet"
		if node.IsOrdered() {
			listType = "ordered"
		}
		depth := indentOf(blockAttrs)
		for item := n.FirstChild(); item != nil; item = item.NextSibling() {
			b.listItem(item, listType, depth)
		}
	case *ast.FencedCodeBlock, *ast.CodeBlock:
		b.codeBlock(n)
	default:
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			b.block(c, blockAttrs)
		}
	}
}

func (b *builder) listItem(item ast.Node, listType string, depth int) {
	attrs := map[string]any{"list": listType}
	if depth > 0 {
		attrs[indentKey] = depth
	}
	for c := item.FirstChild(); c != nil; c = c.NextSibling() {
		switch c.(type) {
		case *ast.List:
			nested := map[string]any{indentKey: depth + 1}
			b.block(c, nested)
		case *ast.Paragraph, *ast.TextBlock:
			b.inlineChildren(c, nil, attrs)
			b.newline(attrs)
		default:
			b.block(c, attrs)
		}
	}
}

func (b *builder) codeBlock(n ast.Node) {
	lines := n.Lines()
	for i := range lines.Len() {
		seg := lines.At(i)
		line := strings.TrimRight(string(seg.Value(b.src)), "\n")
		b.push(line, nil)
		b.newline(map[string]any{"code-block": true})
	}
}

func (b *builder) inlineChildren(n ast.Node, attrs, blockAttrs map[string]any) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		b.inline(c, attrs, blockAttrs)
	}
}

func (b *builder) inline(n ast.Node, attrs, blockAttrs map[string]any) {
	switch node := n.(type) {
	case *ast.Text:
		b.push(string(node.Segment.Value(b.src)), attrs)
		if node.SoftLineBreak() || node.HardLineBreak() {
			b.newline(blockAttrs)
		}
	case *ast.String:
		b.push(string(node.Value), attrs)
	case *ast.Emphasis:
		key := "italic"
		if node.Level == 2 {
			key = "bold"
		}
		b.inlineChildren(n, with(attrs, key, true), blockAttrs)
	case *extast.Strikethrough:
		b.inlineChildren(n, with(attrs, "strike", true), blockAttrs)
	case *ast.CodeSpan:
		b.push(b.textOf(n), with(attrs, "code", true))
	case *ast.Link:
		b.inlineChildren(n, with(attrs, "link", string(node.Destination)), blockAttrs)
	case *ast.AutoLink:
		url := string(node.URL(b.src))
		b.push(string(node.Label(b.src)), with(attrs, "link", url))
	case *ast.RawHTML:
		b.push(b.rawHTML(node), attrs)
	default:
		b.inlineChildren(n, attrs, blockAttrs)
	}
}

func (b *builder) textOf(n ast.Node) string {
	var sb strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if t, ok := c.(*ast.Text); ok {
			sb.Write(t.Segment.Value(b.src))
		}
	}
	return sb.String()
}

func (b *builder) rawHTML(n *ast.RawHTML) string {
	var sb strings.Builder
	for i := range n.Segments.Len() {
		seg := n.Segments.At(i)
		sb.Write(seg.Value(b.src))
	}
	return sb.String()
}

// restoreMentions turns each placeholder back into a real slackmention op.
// Inside code spans and code blocks the original token text is restored
// verbatim instead, so documentation of the syntax never becomes a live ping.
func restoreMentions(ops []Op, mentions []mention) []Op {
	if len(mentions) == 0 {
		return ops
	}
	out := make([]Op, 0, len(ops))
	for _, op := range ops {
		literal := false
		if op.Attributes != nil {
			_, code := op.Attributes["code"]
			_, block := op.Attributes["code-block"]
			literal = code || block
		}

		matches := sentinelRe.FindAllStringSubmatchIndex(op.Insert, -1)
		if matches == nil {
			out = append(out, op)
			continue
		}

		last := 0
		for _, m := range matches {
			if m[0] > last {
				out = append(out, Op{Insert: op.Insert[last:m[0]], Attributes: op.Attributes})
			}
			idx, err := strconv.Atoi(op.Insert[m[2]:m[3]])
			if err != nil || idx >= len(mentions) {
				out = append(out, Op{Insert: op.Insert[m[0]:m[1]], Attributes: op.Attributes})
				last = m[1]
				continue
			}
			ref := mentions[idx]
			if literal {
				out = append(out, Op{Insert: ref.raw, Attributes: op.Attributes})
			} else {
				out = append(out, Op{Insert: ref.label, Attributes: ref.attrs()})
			}
			last = m[1]
		}
		if last < len(op.Insert) {
			out = append(out, Op{Insert: op.Insert[last:], Attributes: op.Attributes})
		}
	}
	return out
}

// compact merges adjacent ops that share identical attributes.
func compact(ops []Op) []Op {
	out := make([]Op, 0, len(ops))
	for _, op := range ops {
		if len(out) > 0 && sameAttrs(out[len(out)-1].Attributes, op.Attributes) {
			out[len(out)-1].Insert += op.Insert
			continue
		}
		out = append(out, op)
	}
	return out
}

// plain builds the text/plain flavor that any app other than Slack receives,
// and that Slack itself falls back to when the rich payload does not reach it.
// Link hrefs are spelled out, because an op's insert holds only the link text:
// dropping the href would make a pasted link disappear rather than degrade.
func plain(ops []Op) string {
	var sb strings.Builder
	for _, op := range ops {
		sb.WriteString(op.Insert)
		if href, ok := op.Attributes["link"].(string); ok && href != "" && href != op.Insert {
			sb.WriteString(" (" + href + ")")
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

func with(attrs map[string]any, key string, val any) map[string]any {
	next := make(map[string]any, len(attrs)+1)
	maps.Copy(next, attrs)
	next[key] = val
	return next
}

func nonEmpty(attrs map[string]any) map[string]any {
	if len(attrs) == 0 {
		return nil
	}
	return attrs
}

func indentOf(attrs map[string]any) int {
	if attrs == nil {
		return 0
	}
	if v, ok := attrs[indentKey].(int); ok {
		return v
	}
	return 0
}

func sameAttrs(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok || !equalAttr(va, vb) {
			return false
		}
	}
	return true
}

func equalAttr(a, b any) bool {
	am, aok := a.(map[string]any)
	bm, bok := b.(map[string]any)
	if aok || bok {
		return aok && bok && sameAttrs(am, bm)
	}
	return a == b
}

// deltaLength counts characters the way Quill does, which is what Slack's
// paste ceiling is measured against.
func deltaLength(ops []Op) int {
	n := 0
	for _, op := range ops {
		n += utf8.RuneCountInString(op.Insert)
	}
	return n
}

var (
	// mrkdwnBoldRe finds Slack-mrkdwn bold. It is valid GFM *italic*, so it
	// converts silently into the wrong thing rather than failing.
	mrkdwnBoldRe = regexp.MustCompile(`(^|[^*\w])\*[^*\s][^*\n]*\*($|[^*\w])`)
	// bareHandleRe finds @name written as prose. It pastes as inert text: only
	// an id token becomes a chip.
	bareHandleRe = regexp.MustCompile(`(^|[^\w<@])@([A-Za-z][A-Za-z0-9._-]{1,30})`)
)

// lintSource reports input that converts cleanly but pastes wrongly. These are
// the failure modes that produce a successful-looking run and a bad message.
// It runs on the token-stripped source, so a label inside a mention token
// cannot be mistaken for prose.
func lintSource(src string, mentions []mention) []string {
	var out []string

	if mrkdwnBoldRe.MatchString(src) {
		out = append(out, "found *single-asterisk* text: that is Slack mrkdwn bold but GFM italic, "+
			"and it will paste as italic - use **bold**")
	}
	if strings.Contains(src, "\u2022") {
		out = append(out, "found a literal bullet character: write list items as \"- item\" so they "+
			"paste as a real list")
	}
	if handles := bareHandleRe.FindAllStringSubmatch(src, -1); handles != nil {
		names := make([]string, 0, len(handles))
		for _, h := range handles {
			names = append(names, "@"+h[2])
		}
		out = append(out, "these read as mentions but will paste as plain text: "+
			strings.Join(names, ", ")+" - use <@USERID|@Display Name>")
	}
	for _, m := range mentions {
		if m.broadcast {
			out = append(out, "broadcast "+m.label+" is stripped when pasted into a thread composer; "+
				"it only survives in a channel's main composer")
			break
		}
	}
	return out
}
