//oriel:kind review

package review

import (
	"cmp"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/prui"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

const readingHelp = "agent/reviews#read"

// readingKey is where a review session keeps the order its agent proposed, with a reason for each file.
const readingKey = "review.reading"

// readingFile is a file of the PR in reading order: why it comes where it does, when the agent said.
type readingFile struct {
	Path string `json:"path"`
	Why  string `json:"why,omitempty"`
}

// readingRow is a file as the review's Files lists it.
type readingRow struct {
	readingFile
	read     bool
	findings int
}

// readingTool is the reading_order agent tool: the review agent proposes the order a reviewer reads the PR in.
func (x *PRReview) readingTool() registry.AgentTool {
	schema := json.RawMessage(`{"type":"object","properties":{"files":{"type":"array","items":{"type":"object","properties":` +
		`{"path":{"type":"string"},"why":{"type":"string"}},"required":["path"]}}},"required":["files"]}`)
	return registry.AgentTool{Name: "reading_order", For: []string{string(core.KindReview)}, InputSchema: schema, Run: x.toolReadingOrder,
		Desc: "Set the order the user reads the pull request's files in, every changed file once: the core of the change first, then " +
			"its wiring, then tests and docs. why is a few words on each: what it holds for the change."}
}

func (x *PRReview) toolReadingOrder(ctx registry.Ctx, a registry.Args) (any, error) {
	id := core.SessionID(registry.SessionOf(ctx))
	if id == "" {
		return nil, fmt.Errorf("reading_order is a review session's")
	}
	b, err := json.Marshal(a["files"])
	if err != nil {
		return nil, err
	}
	var files []readingFile
	if err := json.Unmarshal(b, &files); err != nil || len(files) == 0 {
		return nil, fmt.Errorf("files is a list of { path, why }")
	}
	if err := x.h.Keep(id, readingKey, files); err != nil {
		return nil, err
	}
	return fmt.Sprintf("saved: %d files in order", len(files)), nil
}

// readingOrder is the PR's files in the order to read them: the agent's, then any it left out, by kind (sources, then
// tests, then docs) and path; each with whether it's read and its findings.
func (x *PRReview) readingOrder(se core.SessionState) []readingRow {
	s, ok := x.site(se)
	if !ok || reviewPR(se) == "" {
		return nil
	}
	d := x.detail(s, reviewPR(se))
	x.mu.Lock()
	var paths []string
	for _, f := range d.d.Files {
		paths = append(paths, f.Path)
	}
	x.mu.Unlock()
	slices.SortStableFunc(paths, func(a, b string) int { return cmp.Or(cmp.Compare(fileKind(a), fileKind(b)), strings.Compare(a, b)) })
	var kept []readingFile
	if raw, ok := x.h.Kept(se.ID, readingKey); ok {
		_ = json.Unmarshal(raw, &kept)
	}
	order := make([]readingFile, 0, len(paths))
	for _, f := range kept {
		if slices.Contains(paths, f.Path) && !slices.ContainsFunc(order, func(o readingFile) bool { return o.Path == f.Path }) {
			order = append(order, f)
		}
	}
	for _, p := range paths {
		if !slices.ContainsFunc(order, func(o readingFile) bool { return o.Path == p }) {
			order = append(order, readingFile{Path: p})
		}
	}
	project, _ := prProject(se)
	items := x.items(se)
	rows := make([]readingRow, len(order))
	for i, f := range order {
		rows[i] = readingRow{readingFile: f, read: se.ReviewOf(project.Name, f.Path).Read()}
		for _, it := range items {
			if it.at.File == f.Path {
				rows[i].findings++
			}
		}
	}
	return rows
}

// agentOrdered says session se's agent set the order its files are read in.
func (x *PRReview) agentOrdered(se core.SessionState) bool {
	_, ok := x.h.Kept(se.ID, readingKey)
	return ok
}

// fileOrder has a review's diff list its PR's files in reading order.
func (x *PRReview) fileOrder() uireg.FileOrder {
	return uireg.FileOrder{Name: "review", Order: func(root string) []string {
		se, _, ok := kit.SessionAt(x.h.State(), root)
		if !ok || se.Kind != core.KindReview {
			return nil
		}
		rows := x.readingOrder(se)
		out := make([]string, len(rows))
		for i, r := range rows {
			out[i] = r.Path
		}
		return out
	}}
}

// fileKind is where a file comes in the fallback order: sources, then tests, then docs.
func fileKind(p string) int {
	base := strings.ToLower(path.Base(p))
	switch {
	case strings.HasSuffix(base, ".md") || strings.HasPrefix(p, "docs/") || strings.HasPrefix(base, "readme") || strings.HasPrefix(base, "changelog"):
		return 2
	case strings.Contains(base, "_test.") || strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") || strings.Contains(p, "test/") ||
		strings.Contains(p, "tests/"):
		return 1
	}
	return 0
}

// readCount is how many of the PR's files are read, and how many it has.
func readCount(rows []readingRow) (read, all int) {
	for _, r := range rows {
		if r.read {
			read++
		}
	}
	return read, len(rows)
}

// navSections are a review's navigator: its Brief, its files in reading order (in place of Repos), its findings (in
// place of Requests), and what others said on the PR.
func (x *PRReview) navSections() []registry.Contribution {
	review := []core.Kind{core.KindReview}
	return []registry.Contribution{
		uireg.NavSection{Name: "brief", Title: "Brief", Icon: "doc", Order: 1, Kinds: review, Build: x.briefSection},
		uireg.NavSection{Name: "verdict", Title: "Verdict", Icon: "review", Order: 5, Kinds: review, Build: x.verdictSection},
		uireg.NavSection{Name: "files", Title: "Files", Icon: "files", Order: 15, Kinds: review, Grow: true, Replaces: "repos", Build: x.filesSection},
		uireg.NavSection{Name: "findings", Title: "Findings", Icon: "review", Order: 25, Kinds: review, Grow: true, Replaces: "requests", Build: x.findingsSection,
			Count: func(id core.SessionID) (int, string) {
				if s, ok := x.h.Session(id); ok {
					items := x.items(s.Snapshot())
					return len(items) - triaged(items), "status.needs_you"
				}
				return 0, ""
			}},
		uireg.NavSection{Name: "conversation", Title: "Conversation", Icon: "requests", Order: 30, Kinds: review, Build: x.conversationSection,
			Count: func(id core.SessionID) (int, string) {
				if s, ok := x.h.Session(id); ok {
					return len(conversation(s.Snapshot())), ""
				}
				return 0, ""
			}},
	}
}

// briefSection is the review's Brief in a line: what the PR is, and the step the review is on; a click opens the Brief.
func (x *PRReview) briefSection(c *ui.Ctx, vc uireg.ViewCtx) {
	if vc.Session == nil {
		return
	}
	se, th := *vc.Session, c.Theme()
	title := kit.Label(se)
	if s, ok := x.site(se); ok {
		d := x.detail(s, reviewPR(se))
		x.mu.Lock()
		title = cmp.Or(d.d.Request.Title, title)
		x.mu.Unlock()
	}
	read, all := readCount(x.readingOrder(se))
	if widget.Clickable(c, "brief", ui.Style{Dir: ui.Column, W: ui.Flex(1), Pad: ui.Insets{L: 14, R: 12, T: 2, B: 10}, Gap: 3, Label: "Open the Brief",
		Help: readingHelp}, func(c *ui.Ctx) {
		c.Text("t", title, widget.UIFont(12.5, th.C(theme.Fg)))
		c.Text("n", fmt.Sprintf("%s · %d/%d read", prui.PRLabel(reviewPR(se)), read, all), widget.MonoFont(10.5, th.C(theme.FgFaint)))
	}).Clicked {
		x.run("review.brief.open", nil)
	}
}

// filesSection is the PR's files in reading order: ✓ once read, its findings, and why it comes where it does; a click
// opens its diff. The repos the agent added follow.
func (x *PRReview) filesSection(c *ui.Ctx, vc uireg.ViewCtx) {
	if vc.Session == nil {
		return
	}
	se, th := *vc.Session, c.Theme()
	rows := x.readingOrder(se)
	project, _ := prProject(se)
	read, all := readCount(rows)
	c.Column("files", ui.Style{W: ui.Flex(1), H: ui.Flex(1), ScrollY: true, Pad: ui.Insets{L: 8, R: 8, B: 8}, Gap: 1, Role: ui.RoleList, Label: "Reading order",
		Help: readingHelp}, func(c *ui.Ctx) {
		c.Row("head", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(6, 4), Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
			c.Text("p", project.Name+" · read-only", widget.MonoFont(10.5, th.C(theme.FgFaint)))
			c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
			c.Text("n", fmt.Sprintf("%d/%d read", read, all), widget.MonoFont(10.5, th.C(theme.FgMuted)))
		})
		if len(rows) == 0 {
			c.Text("none", "The pull request's files show here once its code host says.", widget.UIFont(12, th.C(theme.FgFaint)))
		}
		for i, r := range rows {
			mark, tone := "○", th.C(theme.FgGhost)
			if r.read {
				mark, tone = "✓", th.C(theme.OK)
			}
			if widget.Clickable(c, i, ui.Style{Dir: ui.Column, W: ui.Flex(1), Pad: ui.PadXY(6, 4), Gap: 2, Radius: 5, Role: ui.RoleListItem, Label: r.Path,
				Selected: r.read, Help: readingHelp}, func(c *ui.Ctx) {
				c.Row("line", ui.Style{W: ui.Flex(1), Gap: 6, Cross: ui.Center, Clip: true}, func(c *ui.Ctx) {
					c.Text("m", mark, widget.MonoFont(11, tone))
					c.Text("n", path.Base(r.Path), widget.MonoFont(11.5, th.C(theme.Fg)))
					if dir := path.Dir(r.Path); dir != "." {
						c.Text("d", dir, widget.MonoFont(10, th.C(theme.FgFaint)))
					}
					c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
					if r.findings > 0 {
						widget.Badge(c, "f", r.findings, widget.BadgeOpts{Fill: th.C(theme.Warn), Size: 8.5})
					}
				})
				if r.Why != "" {
					c.Row("why", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 17}, Clip: true}, func(c *ui.Ctx) {
						c.Text("t", r.Why, widget.UIFont(11, th.C(theme.FgFaint)))
					})
				}
			}).Clicked {
				x.run("diff.open", registry.Args{"root": project.Dir, "file": r.Path})
			}
		}
		x.otherRepos(c, se, project)
	})
}

// otherRepos are the repos the agent added to read what the change reaches, each read-only: a click shows all its files.
func (x *PRReview) otherRepos(c *ui.Ctx, se core.SessionState, pr core.Project) {
	th := c.Theme()
	for _, p := range se.Projects {
		if p.Name == pr.Name {
			continue
		}
		if widget.Clickable(c, "repo."+p.Name, ui.Style{Dir: ui.Row, W: ui.Flex(1), Pad: ui.Insets{L: 6, R: 6, T: 8, B: 4}, Gap: 6, Radius: 5, Cross: ui.Center,
			Clip: true, Label: "Show " + p.Name + "'s files", Help: readingHelp}, func(c *ui.Ctx) {
			c.Box("mark", ui.Style{W: ui.Px(8), H: ui.Px(8), Radius: 2, Fill: kit.TokenColour(th, se.ProjectColour(p.Name), th.C(theme.Accent))}, nil)
			c.Text("n", p.Name, widget.MonoFont(11.5, th.C(theme.Fg)))
			c.Text("w", "read-only · what the change reaches", widget.MonoFont(10, th.C(theme.FgFaint)))
		}).Clicked {
			x.run("explorer.scope.set", registry.Args{"scope": "all"})
			x.run("view.open", registry.Args{"id": kit.ExplorerView, "place": "dock", "edge": "left", "alone": true, "project": p.Name})
		}
	}
}

// findingsSection is what the review can post, to keep or drop, and a second opinion to ask for: the column the diff's
// right had, in the navigator, so the diff keeps its width.
func (x *PRReview) findingsSection(c *ui.Ctx, vc uireg.ViewCtx) {
	if vc.Session == nil {
		return
	}
	project, _ := prProject(*vc.Session)
	x.column(c, project.Dir, vc.Width)
}

// firstUnread is the first file in reading order not read yet, else the first.
func firstUnread(rows []readingRow) (string, bool) {
	for _, r := range rows {
		if !r.read {
			return r.Path, true
		}
	}
	if len(rows) > 0 {
		return rows[0].Path, true
	}
	return "", false
}
