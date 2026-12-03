package linkpreview

import (
	"html"
	"strings"
	"unicode/utf8"
)

// pageMeta is what a page's head says of it: the card's title, description, site and picture.
type pageMeta struct {
	title, description, site, image string
}

// readHead reads the head of a page's HTML: its <title>, and its og:, twitter: and description <meta>s. It stops at
// </head> or <body>, and skips scripts, styles and comments.
func readHead(doc string) pageMeta {
	if !utf8.ValidString(doc) {
		doc = strings.ToValidUTF8(doc, "�")
	}
	meta := map[string]string{}
	var title string
	for i := 0; i < len(doc); {
		lt := strings.IndexByte(doc[i:], '<')
		if lt < 0 {
			break
		}
		i += lt
		switch rest := doc[i:]; {
		case strings.HasPrefix(rest, "<!--"):
			end := strings.Index(rest, "-->")
			if end < 0 {
				return finish(meta, title)
			}
			i += end + 3
			continue
		}
		name, attrs, n := readTag(doc[i:])
		i += max(n, 1)
		switch name {
		case "/head", "body":
			return finish(meta, title)
		case "script", "style", "title":
			end := strings.Index(strings.ToLower(doc[i:]), "</"+name)
			if end < 0 {
				return finish(meta, title)
			}
			if name == "title" && title == "" {
				title = clean(doc[i : i+end])
			}
			i += end
		case "meta":
			key := strings.ToLower(cmpOr(attrs["property"], attrs["name"]))
			if v := clean(attrs["content"]); key != "" && v != "" {
				if _, seen := meta[key]; !seen {
					meta[key] = v
				}
			}
		}
	}
	return finish(meta, title)
}

func finish(meta map[string]string, title string) pageMeta {
	first := func(keys ...string) string {
		for _, k := range keys {
			if v := meta[k]; v != "" {
				return v
			}
		}
		return ""
	}
	return pageMeta{
		title:       cmpOr(first("og:title", "twitter:title"), title),
		description: first("og:description", "twitter:description", "description"),
		site:        first("og:site_name"),
		image:       first("og:image:secure_url", "og:image:url", "og:image", "twitter:image", "twitter:image:src"),
	}
}

// readTag reads the tag at the start of s ("<meta name=x>"): its lower-case name, "/head" for a closing one, its
// attributes, lower-case names to raw values, and how many bytes it took.
func readTag(s string) (name string, attrs map[string]string, n int) {
	i := 1
	start := i
	for i < len(s) && !isSpace(s[i]) && s[i] != '>' && !(s[i] == '/' && i > start) {
		i++
	}
	name = strings.ToLower(s[start:i])
	attrs = map[string]string{}
	for i < len(s) && s[i] != '>' {
		for i < len(s) && (isSpace(s[i]) || s[i] == '/') {
			i++
		}
		k := i
		for i < len(s) && !isSpace(s[i]) && s[i] != '=' && s[i] != '>' && s[i] != '/' {
			i++
		}
		key := strings.ToLower(s[k:i])
		for i < len(s) && isSpace(s[i]) {
			i++
		}
		val := ""
		if i < len(s) && s[i] == '=' {
			i++
			for i < len(s) && isSpace(s[i]) {
				i++
			}
			if i < len(s) && (s[i] == '"' || s[i] == '\'') {
				q := s[i]
				i++
				v := i
				for i < len(s) && s[i] != q {
					i++
				}
				val = s[v:i]
				if i < len(s) {
					i++
				}
			} else {
				v := i
				for i < len(s) && !isSpace(s[i]) && s[i] != '>' {
					i++
				}
				val = s[v:i]
			}
		}
		if key != "" {
			attrs[key] = val
		} else if i < len(s) && s[i] != '>' {
			i++
		}
	}
	if i < len(s) {
		i++
	}
	return name, attrs, i
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' }

// clean is HTML text as read: its entities decoded and its runs of space one space.
func clean(s string) string { return strings.Join(strings.Fields(html.UnescapeString(s)), " ") }

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
