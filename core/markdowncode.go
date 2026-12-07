package core

import "strings"

// MaskCode is markdown s with its code (fenced blocks and code spans, backticks and all) blanked to spaces, so markup
// written inside code isn't read as markup. Every byte keeps its index: a match in the mask is at the same place in s.
func MaskCode(s string) string {
	if !strings.ContainsAny(s, "`~") {
		return s
	}
	b := []byte(s)
	blank := func(from, to int) {
		for i := from; i < to; i++ {
			if b[i] != '\n' {
				b[i] = ' '
			}
		}
	}
	var fence string // the open fence's run of ` or ~
	for at := 0; at < len(s); {
		end := strings.IndexByte(s[at:], '\n') + at + 1
		if end == at {
			end = len(s)
		}
		f := fenceOf(s[at:end])
		switch {
		case fence == "" && f != "":
			fence = f
		case fence != "" && len(f) >= len(fence) && f[0] == fence[0] && strings.TrimSpace(s[at:end]) == f:
			fence = ""
		case fence == "":
			at = end
			continue
		}
		blank(at, end)
		at = end
	}
	s = string(b)
	for i := 0; i < len(s); {
		if s[i] != '`' || i > 0 && s[i-1] == '\\' {
			i++
			continue
		}
		n := backticks(s, i)
		end := -1
		for j := i + n; j < len(s); {
			if s[j] != '`' {
				j++
				continue
			}
			m := backticks(s, j)
			if m == n {
				end = j + m
				break
			}
			j += m
		}
		if end < 0 {
			i += n // no closing run: the backticks are text
			continue
		}
		blank(i, end)
		i = end
	}
	return string(b)
}

// fenceOf is a code fence's run of ` or ~ when line opens or closes one, indented at most three spaces; else "".
func fenceOf(line string) string {
	t := strings.TrimLeft(line, " ")
	if len(line)-len(t) > 3 || t == "" || t[0] != '`' && t[0] != '~' {
		return ""
	}
	n := 0
	for n < len(t) && t[n] == t[0] {
		n++
	}
	if n < 3 || t[0] == '`' && strings.Contains(t[n:], "`") {
		return ""
	}
	return t[:n]
}

// backticks is the length of the run of backticks at s[i].
func backticks(s string, i int) int {
	n := 0
	for i+n < len(s) && s[i+n] == '`' {
		n++
	}
	return n
}
