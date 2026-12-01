package markdown_test

import (
	"html"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/liamg/oriel/app/kit/markdown"
	"github.com/liamg/oriel/ui/widget"
)

var anchor = regexp.MustCompile(`<a href="([^"]*)">([^<]*)</a>|[^<]+`)

// linked is a paragraph as its links read: its text, each link as [label](address).
func linked(sp []widget.Span) string {
	var b strings.Builder
	for _, s := range sp {
		if s.Link != "" {
			b.WriteString("[" + s.Text + "](" + s.Link + ")")
			continue
		}
		b.WriteString(s.Text)
	}
	return b.String()
}

// linkedHTML is a paragraph of the spec's expected output as linked reads it.
func linkedHTML(h string) string {
	var b strings.Builder
	for _, m := range anchor.FindAllStringSubmatch(h, -1) {
		if m[1] != "" {
			b.WriteString("[" + html.UnescapeString(m[2]) + "](" + html.UnescapeString(m[1]) + ")")
			continue
		}
		b.WriteString(html.UnescapeString(m[0]))
	}
	return b.String()
}

var para = regexp.MustCompile(`<p>.*</p>\n`)

var linkPara = regexp.MustCompile(`^<p>(?:[^<]|<a href="[^"]*">[^<]*</a>)*</p>\n$`)

// Each one-paragraph example of the spec's www and url autolinks reads as the spec reads it: the address linked, less
// the punctuation that ends a sentence and a ) it doesn't open. (Email autolinks aren't read.)
//
// ref:   gfm/spec.md#Autolinks (extension)
// quote: "All such recognized autolinks can only come at the beginning of a line, after whitespace, or any of the delimiting characters `*`, `_`, `~`, and `(`."
func TestMDSpansLinkAddressesAsTheSpecDoes(t *testing.T) {
	b, err := os.ReadFile("../../../spec/gfm/spec.md")
	if err != nil {
		t.Fatal(err)
	}
	spec := string(b)
	start := strings.Index(spec, "\n## Autolinks (extension)\n")
	sec := spec[start : start+strings.Index(spec[start:], "\n## Raw HTML\n")]
	n := 0
	for _, m := range example.FindAllStringSubmatch(sec, -1) {
		mds, wants := strings.Split(m[1], "\n\n"), para.FindAllString(m[2], -1)
		if len(mds) != len(wants) {
			continue
		}
		for i, md := range mds {
			want := wants[i]
			if strings.Contains(md, "\n") || strings.Contains(want, "mailto:") || !linkPara.MatchString(want) {
				continue
			}
			n++
			got, exp := linked(markdown.Spans(md)), linkedHTML(strings.TrimSuffix(strings.TrimPrefix(want, "<p>"), "</p>\n"))
			if got != exp {
				t.Errorf("%q:\n got  %s\n want %s", md, got, exp)
			}
		}
	}
	if n < 14 {
		t.Errorf("checked %d examples", n)
	}
	t.Logf("%d of the spec's examples", n)
}

// A link's text links to its web address (a relative one, an attachment's, is its text), and so does an address in
// angle brackets; one inside code stays code.
//
// ref:   gfm/spec.md#Links
// quote: "An [inline link](@) consists of a [link text] followed immediately"
// ref:   gfm/spec.md#Autolinks
// quote: "[Autolink](@)s are absolute URIs and email addresses inside"
func TestMDSpansLinkInlineLinksAndAutolinks(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"See [the docs](https://example.com/docs) first.", "See [the docs](https://example.com/docs) first."},
		{"its log: [build.log](build.log)", "its log: build.log"},
		{"At <https://example.com/a_b_c>.", "At [https://example.com/a_b_c](https://example.com/a_b_c)."},
		{"Run `curl https://example.com` here", "Run curl https://example.com here"},
		{"Fixed in https://github.com/acme/api/pull/812_x.", "Fixed in [https://github.com/acme/api/pull/812_x](https://github.com/acme/api/pull/812_x)."},
	} {
		if got := linked(markdown.Spans(tt.in)); got != tt.want {
			t.Errorf("%q:\n got  %s\n want %s", tt.in, got, tt.want)
		}
	}
}
