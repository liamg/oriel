package core

import (
	"slices"
	"testing"
)

// Markup inside code is code. spec/gfm/spec.md, "Code spans": "Code span backticks have higher precedence than any
// other inline constructs except HTML tags and autolinks", and "this is not parsed as a link: [not a `link](/foo`)".
// A fenced block's lines are its content: "The content of the code block consists of all subsequent lines, until a
// closing code fence of the same type as the code block began with".
func TestLocalImagesSkipCode(t *testing.T) {
	for md, want := range map[string][]string{
		"see ![shot](/a.png)":                                {"/a.png"},
		"write `![image](/a.png)` for a picture":             nil,
		"two ``![x](/a.png) ` here`` then ![y](/b.png)":      {"/b.png"},
		"an unclosed ` then ![y](/b.png)":                    {"/b.png"},
		"```md\n![x](/a.png)\n```\n![y](/b.png)":             {"/b.png"},
		"~~~~\n![x](/a.png)\n~~~\nstill code ![z](/c.png)\n": nil,
		"[not a `link](/foo.txt`)":                           nil,
	} {
		var got []string
		got = append(got, LocalImages(md)...)
		for _, f := range LocalFiles(md) {
			got = append(got, f.Path)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", md, got, want)
		}
	}
	if m := MaskCode("a `b` c"); m != "a     c" {
		t.Errorf("MaskCode = %q", m)
	}
}
