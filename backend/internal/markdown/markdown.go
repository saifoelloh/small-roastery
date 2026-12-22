// Package markdown renders admin-written Markdown to safe HTML and plain text.
package markdown

import (
	"bufio"
	"bytes"
	"errors"
	stdhtml "html"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
)

// ErrRawHTML is returned by Check when the source contains raw HTML.
var ErrRawHTML = errors.New("raw HTML is not allowed")

// The renderer is left in its safe default: raw HTML is dropped and javascript:, vbscript:, file:, and
// non-image data: URLs are blanked. Hard wraps keep the line breaks of legacy plain-text descriptions.
var md = goldmark.New(
	goldmark.WithExtensions(extension.Table),
	goldmark.WithRendererOptions(html.WithHardWraps()),
)

// Render converts Markdown to HTML. Raw HTML in src never reaches the output.
func Render(src string) (string, error) {
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Check returns ErrRawHTML if src contains an HTML block or inline HTML tag. Code spans, code blocks,
// autolinks, and a bare "<" are not HTML.
func Check(src string) error {
	b := []byte(src)
	root := md.Parser().Parse(text.NewReader(b))
	var found bool
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		switch n.(type) {
		case *ast.HTMLBlock, *ast.RawHTML:
			found = true
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	if found {
		return ErrRawHTML
	}
	return nil
}

// textValue resolves backslash escapes and character references the way the HTML renderer does, so the
// plain text matches the rendered page. Code span text is raw and stays literal.
func textValue(t *ast.Text, src []byte) string {
	v := t.Segment.Value(src)
	if t.IsRaw() {
		return string(v)
	}
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)
	html.DefaultWriter.Write(w, v)
	_ = w.Flush()
	return stdhtml.UnescapeString(buf.String())
}

// PlainText returns the readable text of src: no markup, blocks and line breaks separated by one space.
func PlainText(src string) string {
	b := []byte(src)
	root := md.Parser().Parse(text.NewReader(b))
	var sb strings.Builder
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		switch v := n.(type) {
		case *ast.Text:
			if entering {
				sb.WriteString(textValue(v, b))
				if v.SoftLineBreak() || v.HardLineBreak() {
					sb.WriteByte(' ')
				}
			}
		case *ast.AutoLink:
			if entering {
				sb.Write(v.Label(b))
			}
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			if entering {
				for i := 0; i < n.Lines().Len(); i++ {
					l := n.Lines().At(i)
					sb.Write(l.Value(b))
				}
			}
		}
		if !entering && n.Type() == ast.TypeBlock {
			sb.WriteByte(' ')
		}
		return ast.WalkContinue, nil
	})
	return strings.Join(strings.Fields(sb.String()), " ")
}
