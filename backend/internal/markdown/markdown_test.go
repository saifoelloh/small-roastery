package markdown_test

import (
	"errors"
	"strings"
	"testing"

	"smallroastery/internal/markdown"
)

func render(t *testing.T, src string) string {
	t.Helper()
	got, err := markdown.Render(src)
	if err != nil {
		t.Fatalf("Render(%q): %v", src, err)
	}
	return got
}

func TestRender(t *testing.T) {
	t.Run("[CAT-12] renders emphasis, lists, links, and GFM tables", func(t *testing.T) {
		for src, want := range map[string]string{
			"**bold** and _italic_":            "<strong>bold</strong> and <em>italic</em>",
			"- jasmine\n- honey":               "<li>honey</li>",
			"[shop](/en/coffee)":               `<a href="/en/coffee">shop</a>`,
			"[ext](https://example.com/a?b=1)": `href="https://example.com/a?b=1"`,
			"| a | b |\n|---|---|\n| 1 | 2 |":  "<td>2</td>",
			"### Tasting notes":                "<h3>Tasting notes</h3>",
		} {
			if got := render(t, src); !strings.Contains(got, want) {
				t.Errorf("Render(%q) = %q, want it to contain %q", src, got, want)
			}
		}
	})

	t.Run("[CAT-12] legacy plain text with line breaks keeps its lines", func(t *testing.T) {
		got := render(t, "Bright and juicy.\nSweet finish.")
		if !strings.Contains(got, "<br") {
			t.Errorf("single newline lost: %q", got)
		}
	})

	t.Run("[CAT-12] never emits scripts, event handlers, or dangerous URL schemes", func(t *testing.T) {
		for _, src := range []string{
			"<script>alert(1)</script>",
			"text <img src=x onerror=alert(1)> text",
			"<a href=\"javascript:alert(1)\">x</a>",
			"<div onclick=\"alert(1)\">x</div>",
			"[x](javascript:alert(1))",
			"[x](JaVaScRiPt:alert(1))",
			"[x](&#106;avascript:alert(1))",
			"[x](data:text/html;base64,PHNjcmlwdD4=)",
			"[x](vbscript:msgbox(1))",
			"![x](javascript:alert(1))",
			"<iframe src=\"https://evil.example\"></iframe>",
			"<style>body{display:none}</style>",
		} {
			got := strings.ToLower(render(t, src))
			for _, bad := range []string{"<script", "<iframe", "<style", "<div", "onerror=", "onclick=", "javascript:", "vbscript:", "data:text"} {
				if strings.Contains(got, bad) {
					t.Errorf("Render(%q) = %q contains %q", src, got, bad)
				}
			}
		}

		if got := render(t, "text <img src=x onerror=alert(1)> text"); strings.Contains(got, "<img") {
			t.Errorf("raw <img> reached the output: %q", got)
		}
		if got := render(t, "![x](javascript:alert(1))"); strings.Contains(got, "javascript") {
			t.Errorf("image URL not blanked: %q", got)
		}
	})
}

func TestCheck(t *testing.T) {
	t.Run("[CAT-12] rejects raw HTML blocks and inline tags", func(t *testing.T) {
		for _, src := range []string{
			"<script>alert(1)</script>",
			"hello <b>world</b>",
			"<div>\nblock\n</div>",
			"text <img src=x onerror=alert(1)>",
			"<!-- comment -->",
		} {
			if err := markdown.Check(src); !errors.Is(err, markdown.ErrRawHTML) {
				t.Errorf("Check(%q) = %v, want ErrRawHTML", src, err)
			}
		}
	})

	t.Run("[CAT-12] accepts plain text and Markdown that only looks like HTML", func(t *testing.T) {
		for _, src := range []string{
			"",
			"Bright and juicy.",
			"altitude < 2000 m and > 1500 m",
			"use `<div>` for layout",
			"```\n<script>alert(1)</script>\n```",
			"<https://example.com>",
			"**bold** [link](/en/coffee)",
		} {
			if err := markdown.Check(src); err != nil {
				t.Errorf("Check(%q) = %v, want nil", src, err)
			}
		}
	})
}

func TestPlainText(t *testing.T) {
	t.Run("[CAT-12] strips markup and separates blocks with a space", func(t *testing.T) {
		for src, want := range map[string]string{
			"**Bright** _citrus_":                     "Bright citrus",
			"First.\n\nSecond.":                       "First. Second.",
			"- jasmine\n- honey":                      "jasmine honey",
			"### Notes\n\nSweet [link](/x) here":      "Notes Sweet link here",
			"![Bag of beans](/uploads/a.jpg) caption": "Bag of beans caption",
			"| a | b |\n|---|---|\n| 1 | 2 |":         "a b 1 2",
			"see <https://example.com> now":           "see https://example.com now",
			"```\ngrind fine\n```":                    "grind fine",
			"use `grinder` first":                     "use grinder first",
			"Line one\nLine two":                      "Line one Line two",
			"":                                        "",
		} {
			if got := markdown.PlainText(src); got != want {
				t.Errorf("PlainText(%q) = %q, want %q", src, got, want)
			}
		}
	})

	t.Run("[CAT-12] decodes entities and escapes like the rendered page, but keeps code literal", func(t *testing.T) {
		for src, want := range map[string]string{
			"Tom &amp; Jerry":            "Tom & Jerry",
			"a &lt; b &gt; c":            "a < b > c",
			"it&#39;s &quot;fresh&quot;": `it's "fresh"`,
			"caf&#xE9; &copy;":           "café ©",
			"R&amp;lt;D":                 "R&lt;D",
			`2 \* 3 \& 4`:                "2 * 3 & 4",
			"use `&amp;` literally":      "use &amp; literally",
			"```\n&lt;b&gt;\n```":        "&lt;b&gt;",
			"[a &amp; b](/x)":            "a & b",
			"AT&T &unknown; &#0;":        "AT&T &unknown; \ufffd",
		} {
			if got := markdown.PlainText(src); got != want {
				t.Errorf("PlainText(%q) = %q, want %q", src, got, want)
			}
		}
	})

	t.Run("[CAT-12] does not execute or keep raw HTML text from the source", func(t *testing.T) {
		got := markdown.PlainText("hello <script>alert(1)</script> world")
		if strings.Contains(got, "<") {
			t.Errorf("PlainText kept markup: %q", got)
		}
	})
}
