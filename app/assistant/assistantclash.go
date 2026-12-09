package assistant

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/conversation"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/plugin"
)

// Plans that clash: when a session's plan docs change, or its Start work is pressed, code looks for other live
// sessions in the same repo whose plan docs name the same files or packages; a remark turn reads both plans and
// raises a clash only if they truly contradict. Each pair is checked once per version of their docs.

const momentClash momentKind = "clash"

// planRef is a file or package path a plan names: pricing/round.go, internal/ledger.
var planRef = regexp.MustCompile(`[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)+|[A-Za-z0-9_-]+\.(?:go|ts|tsx|js|jsx|py|rs|rb|java|kt|swift|sql|proto)\b`)

// clashSide is a session as the check reads it.
type clashSide struct {
	id    core.SessionID
	name  string
	dir   string // its workspace root, where its plan docs are
	repos []string
}

// planTouch is what a session's plan docs name, and a hash of them.
type planTouch struct {
	refs    map[string]bool
	version string
}

// clashSoon checks session id's plan against the others in its repos, off the loop.
func (x *Assistant) clashSoon(id core.SessionID) {
	if !x.remarking() {
		return
	}
	var me clashSide
	var others []clashSide
	for _, se := range x.h.State().Sessions {
		if se.Archived || se.Dir == "" {
			continue
		}
		s := clashSide{id: se.ID, name: kit.Label(se), dir: se.Dir}
		for _, p := range se.Projects {
			s.repos = append(s.repos, cmpRepo(p))
		}
		if se.ID == id {
			me = s
		} else {
			others = append(others, s)
		}
	}
	if me.id == "" {
		return
	}
	others = slices.DeleteFunc(others, func(o clashSide) bool {
		return !slices.ContainsFunc(o.repos, func(r string) bool { return slices.Contains(me.repos, r) })
	})
	if len(others) == 0 {
		return
	}
	plugin.Go(x.h, "checking "+me.name+"'s plan against the others", func() {
		mine := planTouches(me.dir)
		if len(mine.refs) == 0 {
			return
		}
		type found struct {
			other  clashSide
			shared []string
			key    string
		}
		var all []found
		for _, o := range others {
			theirs := planTouches(o.dir)
			var shared []string
			for r := range mine.refs {
				if theirs.refs[r] {
					shared = append(shared, r)
				}
			}
			if len(shared) == 0 {
				continue
			}
			slices.Sort(shared)
			pair := []string{string(me.id) + "@" + mine.version, string(o.id) + "@" + theirs.version}
			slices.Sort(pair)
			all = append(all, found{o, shared, strings.Join(pair, "|")})
		}
		x.h.Do(func() {
			for _, f := range all {
				if x.clashSeen[f.key] {
					continue
				}
				if x.clashSeen == nil {
					x.clashSeen = map[string]bool{}
				}
				x.clashSeen[f.key] = true
				text := fmt.Sprintf("%s ↔ %s: both plans name %s. Read both sessions' plan docs (code_read at their workspace roots, PLAN.md first) "+
					"and raise it only if they truly contradict, saying how; else skip.", me.name, f.other.name, strings.Join(f.shared[:min(5, len(f.shared))], ", "))
				x.add(moment{Kind: momentClash, Session: string(me.id), Name: me.name + " ↔ " + f.other.name, Text: text, Notable: true, Key: f.key,
					Offers: []conversation.Item{{Title: "Open " + me.name, Session: string(me.id)}, {Title: "Open " + f.other.name, Session: string(f.other.id)}}})
			}
		})
	})
}

// cmpRepo is the repo a project is of: its checkout's path, or its own when it is the checkout.
func cmpRepo(p core.Project) string {
	if p.Repo != "" {
		return p.Repo
	}
	return p.Dir
}

// planTouches reads the markdown files at dir's root.
func planTouches(dir string) planTouch {
	out := planTouch{refs: map[string]bool{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	h := sha256.New()
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".md") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		h.Write(b)
		for _, r := range planRef.FindAllString(string(b), -1) {
			r = strings.ToLower(strings.Trim(r, "./"))
			if r != "" && !strings.Contains(r, "://") && !strings.HasPrefix(r, "http") {
				out.refs[r] = true
			}
		}
	}
	out.version = fmt.Sprintf("%x", h.Sum(nil))[:12]
	return out
}

// planDocChanged says an edit is to a plan doc at session id's workspace root.
func (x *Assistant) planDocChanged(id core.SessionID, path string) bool {
	se, ok := x.h.State().Session(id)
	if !ok || !strings.EqualFold(filepath.Ext(path), ".md") {
		return false
	}
	dir := se.Snapshot().Dir
	return dir != "" && (filepath.Dir(path) == dir || !strings.Contains(path, string(filepath.Separator)))
}

// watchPlans checks for clashes when a session's plan docs change.
func (x *Assistant) watchPlans(ev core.Event) {
	e, ok := ev.(core.TranscriptAppended)
	if !ok {
		return
	}
	for _, it := range e.Items {
		if it.Diff != nil && x.planDocChanged(e.Session, it.Diff.Path) {
			x.clashSoon(e.Session)
			return
		}
	}
}
