package assistant

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/internal/atomicfile"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// Ori's notes: what it judged worth remembering across conversations, one markdown file each in StateDir/ori/notes,
// with the ids it's about and when it changed in its front matter. They never leave the machine but in Ori's own
// prompts.

const maxNotes = 200

type note struct {
	Name    string    `json:"name"`
	About   []string  `json:"about,omitempty"`
	Updated time.Time `json:"updated"`
	Text    string    `json:"text,omitempty"`
}

var noteName = regexp.MustCompile(`[^a-z0-9-]+`)

func (x *Assistant) notesDir() string {
	if x.StateDir == "" {
		return ""
	}
	return filepath.Join(x.StateDir, "ori", "notes")
}

// notes are every note, newest first.
func (x *Assistant) notes() []note {
	dir := x.notesDir()
	if dir == "" {
		return nil
	}
	ents, _ := os.ReadDir(dir)
	var out []note
	for _, e := range ents {
		if n, ok := readNote(filepath.Join(dir, e.Name())); ok {
			out = append(out, n)
		}
	}
	slices.SortFunc(out, func(a, b note) int { return cmp.Or(b.Updated.Compare(a.Updated), strings.Compare(a.Name, b.Name)) })
	return out
}

func readNote(path string) (note, bool) {
	if filepath.Ext(path) != ".md" {
		return note{}, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return note{}, false
	}
	n := note{Name: strings.TrimSuffix(filepath.Base(path), ".md")}
	text := string(b)
	if rest, ok := strings.CutPrefix(text, "---\n"); ok {
		if head, body, ok := strings.Cut(rest, "\n---\n"); ok {
			text = body
			for _, l := range strings.Split(head, "\n") {
				k, v, _ := strings.Cut(l, ":")
				v = strings.TrimSpace(v)
				switch strings.TrimSpace(k) {
				case "about":
					for _, a := range strings.Split(strings.Trim(v, "[]"), ",") {
						if a = strings.TrimSpace(a); a != "" {
							n.About = append(n.About, a)
						}
					}
				case "updated":
					n.Updated, _ = time.Parse(time.RFC3339, v)
				}
			}
		}
	}
	n.Text = strings.TrimSpace(text)
	return n, true
}

func (x *Assistant) writeNote(n note) error {
	dir := x.notesDir()
	if dir == "" {
		return errors.New("there's nowhere to keep notes")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	body := fmt.Sprintf("---\nabout: [%s]\nupdated: %s\n---\n%s\n", strings.Join(n.About, ", "), n.Updated.Format(time.RFC3339), n.Text)
	return atomicfile.Write(filepath.Join(dir, n.Name+".md"), []byte(body), 0o600)
}

// noteIndex is a line per note, as each conversation and remark starts with: its name, what it's about, its first line.
func noteIndex(ns []note) string {
	if len(ns) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Your notes (read one whole with recall):\n")
	for _, n := range ns {
		first, _, _ := strings.Cut(n.Text, "\n")
		fmt.Fprintf(&b, "- %s", n.Name)
		if len(n.About) > 0 {
			fmt.Fprintf(&b, " [%s]", strings.Join(n.About, ", "))
		}
		fmt.Fprintf(&b, ": %s\n", clipLine(first, 120))
	}
	return b.String()
}

func (x *Assistant) noteTools() []registry.AgentTool {
	return []registry.AgentTool{
		{Name: "remember", Params: map[string]string{"about": "string?", "text": "string", "name": "string?"}, Run: x.toolRemember,
			Desc: "Keep a note for later conversations: something lasting the user told you, or a connection worth keeping. about is the ids it concerns, comma separated (ENG-212, acme/api#4410, a session's id). name updates that note; without it a new one is made. Keep notes short; update one rather than adding another; never copy what the tools read fresh."},
		{Name: "forget", Params: map[string]string{"name": "string"}, Run: x.toolForget, Desc: "Delete a note, by its name."},
		{Name: "recall", ReadOnly: true, Reads: "notes", Params: map[string]string{"query": "string?", "about": "string?"}, Run: x.toolRecall,
			Desc: "Find your notes, whole: by words in them (query) or an id they're about (about); every note with neither."},
	}
}

func (x *Assistant) toolRemember(_ registry.Ctx, p registry.Args) (any, error) {
	text := p.Trimmed("text")
	if text == "" {
		return nil, errors.New("the note is empty")
	}
	name := strings.Trim(noteName.ReplaceAllString(strings.ToLower(p.Trimmed("name")), "-"), "-")
	ns := x.notes()
	i := slices.IndexFunc(ns, func(n note) bool { return n.Name == name })
	if name == "" {
		words := strings.Fields(strings.ToLower(text))
		name = strings.Trim(noteName.ReplaceAllString(strings.Join(words[:min(5, len(words))], "-"), "-"), "-")
		for base, k := name, 2; slices.ContainsFunc(ns, func(n note) bool { return n.Name == name }); k++ {
			name = fmt.Sprintf("%s-%d", base, k)
		}
	}
	if i < 0 && len(ns) >= maxNotes {
		return nil, fmt.Errorf("you have %d notes, the most there can be: merge or forget some first", maxNotes)
	}
	n := note{Name: name, Text: text, Updated: x.h.Clock().Now().UTC()}
	for _, a := range strings.Split(p.Trimmed("about"), ",") {
		if a = strings.TrimSpace(a); a != "" {
			n.About = append(n.About, a)
		}
	}
	if err := x.writeNote(n); err != nil {
		return nil, err
	}
	x.reloadNotes()
	return registry.Acted{Result: "kept as " + name, Line: "noted " + name}, nil
}

func (x *Assistant) toolForget(_ registry.Ctx, p registry.Args) (any, error) {
	name := p.Trimmed("name")
	dir := x.notesDir()
	if dir == "" || name == "" || strings.ContainsAny(name, `/\`) {
		return nil, fmt.Errorf("no note called %q", name)
	}
	if err := os.Remove(filepath.Join(dir, name+".md")); err != nil {
		return nil, fmt.Errorf("no note called %q", name)
	}
	x.reloadNotes()
	return registry.Acted{Result: "forgotten", Line: "forgot " + name}, nil
}

func (x *Assistant) toolRecall(_ registry.Ctx, p registry.Args) (any, error) {
	q, about := strings.ToLower(p.Trimmed("query")), p.Trimmed("about")
	out := []note{}
	for _, n := range x.notes() {
		if about != "" && !slices.ContainsFunc(n.About, func(a string) bool { return strings.EqualFold(a, about) }) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(n.Name+" "+n.Text), q) {
			continue
		}
		out = append(out, n)
	}
	return out, nil
}

// memoryList is the Memory section: Ori's notes, each with Open (in the editor) and Delete.
func (x *Assistant) memoryList(c *ui.Ctx) {
	th := c.Theme()
	if len(x.memo) == 0 {
		c.Text("none", "no notes yet", widget.MonoFont(11, th.C(theme.FgGhost)))
		return
	}
	for _, n := range x.memo {
		first, _, _ := strings.Cut(n.Text, "\n")
		c.Row("note."+n.Name, ui.Style{W: ui.Flex(1), Gap: 6, Cross: ui.Center, Role: ui.RoleGroup, Label: n.Name}, func(c *ui.Ctx) {
			c.Column("t", ui.Style{W: ui.Flex(1), Gap: 1}, func(c *ui.Ctx) {
				c.Text("n", n.Name, widget.MonoFont(11, th.C(theme.FgMuted)))
				c.Text("f", first, widget.UIFont(11, th.C(theme.FgFaint)))
			})
			if widget.IconButton(c, "open", "↗", widget.IconButtonOpts{Label: "Open " + n.Name, Help: assistantHelp + "#memory"}) {
				kit.RunOrNotify(x.h, "assistant", "editor.open", registry.Args{"path": filepath.Join(x.notesDir(), n.Name+".md")})
			}
			if widget.IconButton(c, "delete", "✕", widget.IconButtonOpts{Label: "Delete " + n.Name, Help: assistantHelp + "#memory"}) {
				x.places.Remove(filepath.Join(x.notesDir(), n.Name+".md"))
				x.memo = slices.DeleteFunc(slices.Clone(x.memo), func(o note) bool { return o.Name == n.Name })
			}
		})
	}
}

// reloadNotes reads the notes again for the Memory section, off the loop.
func (x *Assistant) reloadNotes() {
	plugin.Go(x.h, "Ori's notes", func() {
		ns := x.notes()
		x.h.Do(func() { x.memo = ns; x.h.Redraw() })
	})
}
