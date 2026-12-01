package markdown

import "strings"

// autolinkAt is the link that starts at s[i], if one does, as GFM's autolink extension finds them (spec/gfm,
// "Autolinks (extension)"): at a line's start, after a space or one of *, _, ~ and (; a scheme (http://, https://,
// ftp://) or www., then a valid domain, then anything up to a space or a <, less its trailing punctuation. It answers
// the link's length in s and its address, http:// put before a www. one.
func autolinkAt(s string, i int) (n int, url string, ok bool) {
	if i > 0 && !strings.ContainsRune(" \t\n*_~(", rune(s[i-1])) {
		return 0, "", false
	}
	rest := s[i:]
	scheme := ""
	for _, p := range []string{"http://", "https://", "ftp://", "www."} {
		if strings.HasPrefix(rest, p) {
			scheme = p
			break
		}
	}
	if scheme == "" {
		return 0, "", false
	}
	end := strings.IndexAny(rest, " \t\n<")
	if end < 0 {
		end = len(rest)
	}
	link := trimAutolink(rest[:end])
	if len(link) <= len(scheme) {
		return 0, "", false
	}
	host := link[len(scheme):]
	if scheme == "www." {
		host = link
	}
	if !validDomain(host) {
		return 0, "", false
	}
	url = link
	if scheme == "www." {
		url = "http://" + link
	}
	return len(link), url, true
}

// validDomain says the domain that starts s is valid: segments of letters, digits, _ and -, at least two, joined by
// periods, with no _ in the last two.
func validDomain(s string) bool {
	end := strings.IndexFunc(s, func(r rune) bool {
		return !(r == '.' || r == '_' || r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')
	})
	if end < 0 {
		end = len(s)
	}
	segs := strings.Split(strings.TrimRight(s[:end], "."), ".")
	if len(segs) < 2 {
		return false
	}
	for _, seg := range segs {
		if seg == "" {
			return false
		}
	}
	return !strings.Contains(segs[len(segs)-1]+segs[len(segs)-2], "_")
}

// trimAutolink takes off what ends a link but isn't part of it: trailing punctuation, a ) it doesn't open, and an
// entity reference's ;.
func trimAutolink(s string) string {
	for {
		switch n := len(s); {
		case n == 0:
			return s
		case strings.ContainsRune("?!.,:*_~", rune(s[n-1])):
			s = s[:n-1]
		case s[n-1] == ')' && strings.Count(s, ")") > strings.Count(s, "("):
			s = s[:n-1]
		case s[n-1] == ';':
			amp := strings.LastIndexByte(s, '&')
			if amp < 0 || amp == n-2 || strings.IndexFunc(s[amp+1:n-1], func(r rune) bool {
				return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')
			}) >= 0 {
				return s
			}
			s = s[:amp]
		default:
			return s
		}
	}
}

// webAddress says a link's address is the web's, or an email's: what the browser opens.
func webAddress(u string) bool {
	for _, p := range []string{"http://", "https://", "mailto:"} {
		if strings.HasPrefix(u, p) {
			return true
		}
	}
	return false
}
