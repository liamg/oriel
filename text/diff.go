package text

import (
	"bytes"
	"unicode/utf8"

	"github.com/liamg/oriel/internal/diff"
)

// Diff is the replaces that turn s into to, in order: the lines that differ, each cut to the bytes that do. What's
// the same is left alone, so the anchors in it keep their places.
func (s Snapshot) Diff(to []byte) []Replace {
	from := s.Bytes()
	pre, suf := sameEnds(from, to)
	a, b := splitLines(from[pre:len(from)-suf]), splitLines(to[pre:len(to)-suf])
	ops := diff.Script(a, b)
	var out []Replace
	at, bt, i, j := pre, pre, 0, 0
	for k := 0; k < len(ops); {
		if ops[k] == '=' {
			at, bt, i, j, k = at+len(a[i]), bt+len(b[j]), i+1, j+1, k+1
			continue
		}
		a0, b0 := at, bt
		for ; k < len(ops) && ops[k] != '='; k++ {
			if ops[k] == '-' {
				at, i = at+len(a[i]), i+1
			} else {
				bt, j = bt+len(b[j]), j+1
			}
		}
		if r := narrow(a0, from[a0:at], to[b0:bt]); r.Range.Len() > 0 || len(r.Text) > 0 {
			out = append(out, r)
		}
	}
	return out
}

// sameEnds is how many bytes from and to start and end with alike, in whole lines.
func sameEnds(from, to []byte) (pre, suf int) {
	n := min(len(from), len(to))
	for pre < n && from[pre] == to[pre] {
		pre++
	}
	pre = bytes.LastIndexByte(from[:pre], '\n') + 1
	for suf < n-pre && from[len(from)-1-suf] == to[len(to)-1-suf] {
		suf++
	}
	lineEnd := func(x []byte) bool { e := len(x) - suf; return e == pre || x[e-1] == '\n' }
	for suf > 0 && !(lineEnd(from) && lineEnd(to)) {
		suf--
	}
	return pre, suf
}

// splitLines splits b after each newline.
func splitLines(b []byte) []string {
	var out []string
	for len(b) > 0 {
		i := bytes.IndexByte(b, '\n') + 1
		if i == 0 {
			i = len(b)
		}
		out = append(out, string(b[:i]))
		b = b[i:]
	}
	return out
}

// narrow is the replace of old, at off, by new, less what they start and end with alike, cut between runes.
func narrow(off int, old, new []byte) Replace {
	p := 0
	for p < len(old) && p < len(new) && old[p] == new[p] {
		p++
	}
	for p > 0 && (p < len(old) && !utf8.RuneStart(old[p]) || p < len(new) && !utf8.RuneStart(new[p])) {
		p--
	}
	q := 0
	for q < len(old)-p && q < len(new)-p && old[len(old)-1-q] == new[len(new)-1-q] {
		q++
	}
	for q > 0 && (!utf8.RuneStart(old[len(old)-q]) || !utf8.RuneStart(new[len(new)-q])) {
		q--
	}
	return Replace{Range: Range{off + p, off + len(old) - q}, Text: new[p : len(new)-q]}
}
