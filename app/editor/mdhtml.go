package editor

import (
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/liamg/oriel/core"
)

// mdImage is an image in markdown: ![alt](src) or <img>, with the size its attributes ask for.
type mdImage struct {
	Src, Alt string
	W, H     float32 // in pixels; 0 when not given
	WPct     float32 // a width given as a share of the column, 0..1
}

// htmlTok is a piece of HTML: text, a start or end tag with its attributes, or a comment.
type htmlTok struct {
	kind  byte // 't' text, '<' start, '/' end, '!' comment
	name  string
	attrs map[string]string
	text  string
}

// htmlTokens splits s into text, tags and comments. A '<' that starts no tag is text.
func htmlTokens(s string) []htmlTok {
	var out []htmlTok
	text := func(t string) {
		if t == "" {
			return
		}
		if n := len(out); n > 0 && out[n-1].kind == 't' {
			out[n-1].text += t
			return
		}
		out = append(out, htmlTok{kind: 't', text: t})
	}
	for len(s) > 0 {
		i := strings.IndexByte(s, '<')
		if i < 0 {
			text(s)
			break
		}
		text(s[:i])
		s = s[i:]
		if strings.HasPrefix(s, "<!--") {
			end := strings.Index(s, "-->")
			if end < 0 {
				end = len(s) - 3
			}
			out = append(out, htmlTok{kind: '!', text: s[4:max(end, 4)]})
			s = s[end+3:]
			continue
		}
		t, n := htmlTag(s)
		if n == 0 {
			text("<")
			s = s[1:]
			continue
		}
		out = append(out, t)
		s = s[n:]
	}
	return out
}

// htmlTag reads the tag s starts with, and how long it is; 0 when s doesn't start with one.
func htmlTag(s string) (htmlTok, int) {
	t := htmlTok{kind: '<'}
	i := 1
	if i < len(s) && s[i] == '/' {
		t.kind = '/'
		i++
	}
	start := i
	for i < len(s) && (isAlpha(s[i]) || i > start && (s[i] >= '0' && s[i] <= '9' || s[i] == '-')) {
		i++
	}
	if i == start {
		return t, 0
	}
	t.name = strings.ToLower(s[start:i])
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == '/') {
			i++
		}
		if i >= len(s) {
			return t, 0
		}
		if s[i] == '>' {
			return t, i + 1
		}
		k := i
		for i < len(s) && !strings.ContainsRune(" \t\n\r=>/", rune(s[i])) {
			i++
		}
		name, val := strings.ToLower(s[k:i]), ""
		if i < len(s) && s[i] == '=' {
			i++
			if i < len(s) && (s[i] == '"' || s[i] == '\'') {
				q := s[i]
				e := strings.IndexByte(s[i+1:], q)
				if e < 0 {
					return t, 0
				}
				val = s[i+1 : i+1+e]
				i += e + 2
			} else {
				k := i
				for i < len(s) && !strings.ContainsRune(" \t\n\r>", rune(s[i])) {
					i++
				}
				val = s[k:i]
			}
		}
		if t.attrs == nil {
			t.attrs = map[string]string{}
		}
		t.attrs[name] = html.UnescapeString(val)
	}
	return t, 0
}

func isAlpha(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

// htmlBlockTags are the tags that start an HTML block in markdown, as GitHub renders a README's.
var htmlBlockTags = map[string]bool{"p": true, "div": true, "center": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true,
	"h6": true, "details": true, "summary": true, "picture": true, "table": true, "ul": true, "ol": true, "li": true, "hr": true, "br": true,
	"section": true, "figure": true, "blockquote": true, "dl": true, "pre": true}

var htmlStart = regexp.MustCompile(`^\s{0,3}<(!--|/?([A-Za-z][A-Za-z0-9]*))`)

// startsHTMLBlock reports whether a line starts an HTML block: a block tag or a comment.
func startsHTMLBlock(line string) bool {
	m := htmlStart.FindStringSubmatch(line)
	return m != nil && (m[1] == "!--" || htmlBlockTags[strings.ToLower(m[2])])
}

// htmlBlocks turns an HTML block, lines [line, end] of the source, into markdown blocks: headings, paragraphs with
// their images and alignment, list items and rules. Inline tags become the inline markdown they mean (<b> **, <code>
// and <kbd> `); comments and tags it doesn't know are dropped.
func htmlBlocks(src string, line, end int) []mdBlock {
	var out []mdBlock
	cur := mdBlock{Kind: mdPara, Line: line, End: end}
	var text strings.Builder
	var aligns []string
	align := func() string {
		for i := len(aligns) - 1; i >= 0; i-- {
			if aligns[i] != "" {
				return aligns[i]
			}
		}
		return ""
	}
	flush := func() {
		t := strings.Join(strings.Fields(text.String()), " ")
		t = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(t, "** **", " "), "****", ""))
		if t != "" && t != "**" || len(cur.Images) > 0 {
			cur.Text, cur.Align = t, align()
			out = append(out, cur)
		}
		cur = mdBlock{Kind: mdPara, Line: line, End: end}
		text.Reset()
	}
	for _, tk := range htmlTokens(src) {
		switch tk.kind {
		case 't':
			text.WriteString(html.UnescapeString(tk.text))
		case '<':
			switch tk.name {
			case "h1", "h2", "h3", "h4", "h5", "h6":
				flush()
				aligns = append(aligns, tk.attrs["align"])
				cur.Kind, cur.Level = mdHeading, int(tk.name[1]-'0')
			case "p", "div", "section", "figure", "blockquote", "table", "tr", "details", "dl", "pre", "ul", "ol":
				flush()
				aligns = append(aligns, tk.attrs["align"])
			case "center":
				flush()
				aligns = append(aligns, "center")
			case "summary":
				flush()
				text.WriteString("**▸ ")
			case "li":
				flush()
				cur.Kind, cur.Mark = mdItem, "•"
			case "br":
				flush()
			case "hr":
				flush()
				out = append(out, mdBlock{Kind: mdRule, Line: line, End: end})
			case "img":
				cur.Images = append(cur.Images, imgAttrs(tk.attrs))
			case "b", "strong":
				text.WriteString(" **")
			case "code", "kbd", "tt", "samp":
				text.WriteString("`")
			case "td", "th":
				text.WriteString(" ")
			}
		case '/':
			switch tk.name {
			case "h1", "h2", "h3", "h4", "h5", "h6", "p", "div", "section", "figure", "blockquote", "table", "tr", "details", "dl", "pre",
				"ul", "ol", "center":
				flush()
				if len(aligns) > 0 {
					aligns = aligns[:len(aligns)-1]
				}
			case "summary":
				text.WriteString("**")
				flush()
			case "li":
				flush()
			case "b", "strong":
				text.WriteString("** ")
			case "code", "kbd", "tt", "samp":
				text.WriteString("`")
			}
		}
	}
	flush()
	return out
}

// imgAttrs is the image an <img> tag's attributes describe.
func imgAttrs(a map[string]string) mdImage {
	im := mdImage{Src: a["src"], Alt: a["alt"]}
	if w := strings.TrimSpace(a["width"]); strings.HasSuffix(w, "%") {
		if f, err := strconv.ParseFloat(strings.TrimSuffix(w, "%"), 32); err == nil {
			im.WPct = float32(f) / 100
		}
	} else {
		im.W = pixels(w)
	}
	im.H = pixels(a["height"])
	return im
}

func pixels(s string) float32 {
	f, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(s), "px"), 32)
	if err != nil || f <= 0 {
		return 0
	}
	return float32(f)
}

var (
	mdImageRe   = regexp.MustCompile(`!\[([^\]]*)\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)`)
	mdLinkedImg = regexp.MustCompile(`\[\s*(!\[[^\]]*\]\([^)]*\))\s*\]\([^)]*\)`)
	htmlImgRe   = regexp.MustCompile(`(?is)<img\b[^>]*>`)
)

// mdUnlinkImages is s with each image inside a link left alone, outside code spans; and its code masked
// (core.MaskCode).
func mdUnlinkImages(s string) (string, string) {
	m := core.MaskCode(s)
	ms := mdLinkedImg.FindAllStringSubmatchIndex(m, -1)
	for i := len(ms) - 1; i >= 0; i-- {
		x := ms[i]
		s = s[:x[0]] + s[x[2]:x[3]] + s[x[1]:]
	}
	if len(ms) > 0 {
		m = core.MaskCode(s)
	}
	return s, m
}

// mdImagesAt are where a paragraph's images are, markdown's and HTML's, in order; m is its code masked.
func mdImagesAt(m string) [][]int {
	at := append(mdImageRe.FindAllStringIndex(m, -1), htmlImgRe.FindAllStringIndex(m, -1)...)
	slices.SortFunc(at, func(a, b []int) int { return a[0] - b[0] })
	return at
}

// mdTakeImages takes the images out of a paragraph's inline markdown: ![alt](src), one inside a link, and <img>, but
// none inside a code span. It returns the text without them.
func mdTakeImages(s string) (string, []mdImage) {
	if !strings.Contains(s, "![") && !strings.Contains(strings.ToLower(s), "<img") {
		return s, nil
	}
	s, m := mdUnlinkImages(s)
	var out []mdImage
	var text strings.Builder
	from := 0
	for _, x := range mdImagesAt(m) {
		if x[0] < from {
			continue
		}
		img := s[x[0]:x[1]]
		if sm := mdImageRe.FindStringSubmatch(img); sm != nil && strings.HasPrefix(img, "![") {
			out = append(out, mdImage{Alt: sm[1], Src: sm[2]})
		} else if t, n := htmlTag(img); n > 0 {
			out = append(out, imgAttrs(t.attrs))
		}
		text.WriteString(s[from:x[0]])
		from = x[1]
	}
	text.WriteString(s[from:])
	return strings.TrimSpace(text.String()), out
}

// mdImageLine says a line is only images, markdown's or HTML's.
func mdImageLine(t string) bool {
	text, imgs := mdTakeImages(t)
	return text == "" && len(imgs) > 0
}

// mdPart is a run of a paragraph's text, or of its images.
type mdPart struct {
	text   string
	images []mdImage
}

// mdSplitImages cuts a paragraph's inline markdown at its images, in order: its text and its runs of images (with
// only space between them). One without images is a single part.
func mdSplitImages(s string) []mdPart {
	if !strings.Contains(s, "![") && !strings.Contains(strings.ToLower(s), "<img") {
		return []mdPart{{text: s}}
	}
	s, m := mdUnlinkImages(s)
	at := mdImagesAt(m)
	if len(at) == 0 {
		return []mdPart{{text: s}}
	}
	var out []mdPart
	from := 0
	for _, m := range at {
		if m[0] < from {
			continue // inside one taken already
		}
		if t := strings.TrimSpace(s[from:m[0]]); t != "" {
			out = append(out, mdPart{text: t})
		}
		_, imgs := mdTakeImages(s[m[0]:m[1]])
		if n := len(out); n > 0 && out[n-1].text == "" {
			out[n-1].images = append(out[n-1].images, imgs...)
		} else {
			out = append(out, mdPart{images: imgs})
		}
		from = m[1]
	}
	if t := strings.TrimSpace(s[from:]); t != "" {
		out = append(out, mdPart{text: t})
	}
	return out
}

// mdInlineHTML is inline markdown with its HTML made markdown: <b> and <strong> bold, <code> and <kbd> code, <br> a
// space, entities decoded, comments and other tags dropped.
func mdInlineHTML(s string) string {
	if !strings.ContainsAny(s, "<&") {
		return s
	}
	var b strings.Builder
	for i, part := range strings.Split(s, "`") {
		if i > 0 {
			b.WriteByte('`')
		}
		if i%2 == 1 {
			b.WriteString(part) // inside a code span
			continue
		}
		for _, tk := range htmlTokens(part) {
			switch tk.kind {
			case 't':
				b.WriteString(html.UnescapeString(tk.text))
			case '<', '/':
				switch tk.name {
				case "b", "strong":
					b.WriteString("**")
				case "code", "kbd", "tt", "samp":
					b.WriteString("`")
				case "br":
					b.WriteString(" ")
				}
			}
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
