package linkpreview

import "testing"

// A page's head gives its card: Open Graph first, then Twitter's tags, then <title> and the description <meta>;
// attributes in any order, quoted either way or not, entities decoded; what's after </head> or in a script isn't read.
func TestReadHead(t *testing.T) {
	for _, tc := range []struct {
		name, doc string
		want      pageMeta
	}{
		{"open graph", `<!doctype html><html><head><meta charset="utf-8"><title>Fallback</title>
			<meta property="og:title" content="Rate limits, explained">
			<meta content='How a token bucket keeps one key from starving the rest.' property='og:description'>
			<meta property=og:site_name content=Example>
			<meta property="og:image" content="/img/card.png"></head><body><meta property="og:title" content="not this"></body>`,
			pageMeta{title: "Rate limits, explained", description: "How a token bucket keeps one key from starving the rest.", site: "Example", image: "/img/card.png"}},
		{"twitter and title", `<HTML><HEAD><TITLE>
			Tom &amp; Jerry   &mdash; a page</TITLE><META NAME="twitter:image" CONTENT="https://cdn.example/x.jpg"/>
			<meta name="description" content="Cats &lt;3 mice">`,
			pageMeta{title: "Tom & Jerry — a page", description: "Cats <3 mice", image: "https://cdn.example/x.jpg"}},
		{"scripts and comments", `<head><script>var s = "<meta property='og:title' content='trap'>";</script>
			<!-- <meta property="og:title" content="commented"> --><style>.a<b{}</style><meta property="og:title" content="Real"></head>`,
			pageMeta{title: "Real"}},
		{"nothing", `plain text, no tags at all`, pageMeta{}},
		{"cut short", `<head><title>Half a tit`, pageMeta{}},
	} {
		if got := readHead(tc.doc); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
