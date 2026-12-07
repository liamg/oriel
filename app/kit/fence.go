package kit

import (
	"context"
	"strings"

	"github.com/liamg/oriel/syntax"
	"github.com/liamg/oriel/syntax/tree"
)

// fenceAliases are fence info strings that name a language by neither its name, an extension nor an interpreter.
var fenceAliases = map[string]string{
	"shell": "bash", "zsh": "bash", "console": "bash", "shellsession": "bash",
	"golang": "go", "c#": "c_sharp", "csharp": "c_sharp", "jsonc": "json", "json5": "json",
	"docker": "dockerfile", "makefile": "make", "gitconfig": "ini",
}

// FenceLanguage is the language a code fence's info string names (```go, ```sh, ```py): by its name, an alias,
// a file extension, a file name or an interpreter.
func FenceLanguage(s *syntax.Set, info string) (*syntax.Language, bool) {
	f := strings.Fields(info)
	if len(f) == 0 {
		return nil, false
	}
	name := strings.ToLower(strings.Trim(f[0], "{}."))
	if a, ok := fenceAliases[name]; ok {
		name = a
	}
	if l, ok := s.Language(name); ok && l.Grammar != nil {
		return l, true
	}
	if l, ok := s.ForFile("x."+name, nil); ok {
		return l, true
	}
	if l, ok := s.ForFile(f[0], nil); ok {
		return l, true
	}
	return s.ForFile("", []byte("#!"+name))
}

// codeKey is a snippet of code in a language.
type codeKey struct {
	lang *syntax.Language
	src  string
}

func highlightCode(_ context.Context, k codeKey) ([]tree.Span, error) {
	ps, err := syntax.Borrow(k.lang)
	if err != nil {
		return nil, err
	}
	defer ps.Release()
	ps.Parse([]byte(k.src))
	return ps.Highlights(0, len(k.src))
}

// Code is src highlighted as the language a code fence's info string names, made off the loop: nil until it's
// made, and for a language there's no grammar for.
func (r *Reads) Code(info, src string) []tree.Span {
	lang, ok := FenceLanguage(r.langs(), info)
	if !ok {
		return nil
	}
	r.q.run()
	hl, st := r.Codes.Get(codeKey{lang, src})
	r.note(st)
	return hl
}
