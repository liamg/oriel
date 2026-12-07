package core

import (
	"cmp"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/liamg/oriel/internal/imagex"
)

var (
	mdImage   = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	mdImgDest = regexp.MustCompile(`!\[[^\]]*\]\(\s*(<[^>]+>|[^)\s]+)`)
	mdLink    = regexp.MustCompile(`(^|[^!])\[([^\]]*)\]\(\s*(<[^>]+>|[^)\s]+)`)
	mdComment = regexp.MustCompile(`(?s)<!--.*?(-->|$)`)
	mdTag     = regexp.MustCompile(`</?[A-Za-z][A-Za-z0-9-]*(\s[^<>]*)?/?>`)
	mdInline  = strings.NewReplacer("`", "", "**", "", "__", "", "~~", "")
	mdStar    = regexp.MustCompile(`\*([^\s*](?:[^*]*[^\s*])?)\*`)
	mdUnder   = regexp.MustCompile(`(^|[^\w])_([^\s_](?:[^_]*[^\s_])?)_($|[^\w])`)
)

// PlainMarkdown is markdown as plain text: images, HTML comments and tags go, and inline markup (`code`, **bold**,
// *emphasis*, [links](url)) keeps only its text. An underscore inside a word (snake_case) isn't emphasis.
func PlainMarkdown(s string) string {
	s = mdComment.ReplaceAllString(s, "")
	s = mdImage.ReplaceAllString(s, "")
	s = mdTag.ReplaceAllString(s, "")
	s = mdInline.Replace(s)
	s = mdStar.ReplaceAllString(s, "$1")
	s = mdUnder.ReplaceAllString(s, "$1$2$3")
	for {
		i := strings.Index(s, "](")
		if i < 0 {
			break
		}
		j := strings.Index(s[i:], ")")
		open := strings.LastIndex(s[:i], "[")
		if j < 0 || open < 0 {
			break
		}
		s = s[:open] + s[open+1:i] + s[i+j+1:]
	}
	return s
}

// Summary is markdown's first line of plain text, for places that show it unrendered: a title, a list's preview.
func Summary(s string) string {
	for line := range strings.Lines(PlainMarkdown(s)) {
		if line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#>")); line != "" {
			return line
		}
	}
	return ""
}

// LocalImages are the pictures on this machine markdown shows: its images with absolute paths, outside code.
func LocalImages(md string) []string {
	var out []string
	for _, m := range mdImgDest.FindAllStringSubmatchIndex(MaskCode(md), -1) {
		p := strings.TrimPrefix(strings.Trim(md[m[2]:m[3]], "<>"), "file://")
		if filepath.IsAbs(p) && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// LocalFile is a file on this machine markdown links to, other than a picture: an attachment.
type LocalFile struct{ Name, Path string }

// LocalFiles are the files on this machine markdown links to, pictures aside: its links with absolute paths, outside
// code.
func LocalFiles(md string) []LocalFile {
	var out []LocalFile
	for _, m := range mdLink.FindAllStringSubmatchIndex(MaskCode(md), -1) {
		p := strings.TrimPrefix(strings.Trim(md[m[6]:m[7]], "<>"), "file://")
		if !filepath.IsAbs(p) || imagex.IsImage(p) || slices.ContainsFunc(out, func(f LocalFile) bool { return f.Path == p }) {
			continue
		}
		out = append(out, LocalFile{Name: cmp.Or(md[m[4]:m[5]], filepath.Base(p)), Path: p})
	}
	return out
}
