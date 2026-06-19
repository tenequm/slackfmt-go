// Package render converts GitHub-flavored Markdown into Slack's internal
// rich-text clipboard representation: a Quill "slack/texty" Delta plus a
// plain-text fallback. Mention tokens written as <@USERID> or <@USERID|@Label>
// become real Slack mention entities so they resolve to chips on paste.
package render

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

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
}

const indentKey = "indent"

var mentionRe = regexp.MustCompile(`<@([UW][A-Z0-9]+)(?:\|([^>]*))?>`)

type builder struct {
	src []byte
	ops []Op
}

// Convert renders Markdown into a Slack Delta result.
func Convert(markdown string) (Result, error) {
	src := []byte(markdown)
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

	// Compact first: goldmark splits a mention token across text ops at its
	// `<` and space boundaries, so reassemble before matching.
	ops := injectMentions(compact(b.ops))
	mentions := 0
	for _, op := range ops {
		if op.Attributes != nil {
			if _, ok := op.Attributes["slackmention"]; ok {
				mentions++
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
	return Result{DeltaJSON: string(data), Plain: plain(ops), Mentions: mentions}, nil
}

// blockBounds returns the source byte range a block spans, descending into
// children for container blocks (lists, blockquotes) that hold no lines of
// their own. Used to detect blank-line gaps between top-level blocks.
func blockBounds(n ast.Node) (start, stop int, ok bool) {
	if lines := n.Lines(); lines != nil && lines.Len() > 0 {
		return lines.At(0).Start, lines.At(lines.Len() - 1).Stop, true
	}
	start, stop = 1<<62, -1
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		cs, ce, cok := blockBounds(c)
		if !cok {
			continue
		}
		ok = true
		if cs < start {
			start = cs
		}
		if ce > stop {
			stop = ce
		}
	}
	return start, stop, ok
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

// injectMentions splits <@USERID|label> tokens out of text inserts into real
// slackmention ops, leaving code spans/blocks untouched.
func injectMentions(ops []Op) []Op {
	out := make([]Op, 0, len(ops))
	for _, op := range ops {
		if op.Attributes != nil {
			if _, code := op.Attributes["code"]; code {
				out = append(out, op)
				continue
			}
			if _, cb := op.Attributes["code-block"]; cb {
				out = append(out, op)
				continue
			}
		}
		matches := mentionRe.FindAllStringSubmatchIndex(op.Insert, -1)
		if matches == nil {
			out = append(out, op)
			continue
		}
		last := 0
		for _, m := range matches {
			if m[0] > last {
				out = append(out, Op{Insert: op.Insert[last:m[0]], Attributes: op.Attributes})
			}
			id := op.Insert[m[2]:m[3]]
			label := "@" + id
			if m[4] >= 0 {
				label = op.Insert[m[4]:m[5]]
			}
			out = append(out, Op{
				Insert: label,
				Attributes: map[string]any{"slackmention": map[string]any{
					"id": id, "label": label, "mention": false, "unverified": false,
				}},
			})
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

func plain(ops []Op) string {
	var sb strings.Builder
	for _, op := range ops {
		sb.WriteString(op.Insert)
	}
	return strings.TrimRight(sb.String(), "\n")
}

func with(attrs map[string]any, key string, val any) map[string]any {
	next := make(map[string]any, len(attrs)+1)
	for k, v := range attrs {
		next[k] = v
	}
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
