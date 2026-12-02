package ship

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit/markdown"
	"github.com/liamg/oriel/app/kit/prui"

	"github.com/liamg/oriel/app/kit/work"

	"github.com/liamg/oriel/registry/services"

	"github.com/liamg/oriel/agent/packs"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/app/kit/sessionkit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// AIReviewView is the second opinion's column at the diff's right, in a session whose change is its own, once one's
// been asked for: the findings of another agent that reads the change and changes nothing. A review session lists its
// comments in its own column.
const AIReviewView = kit.DiffRight + "50-ai-review"

// AIReviewAskView is the way to a second opinion in the diff's header, while there's a change and none's been asked
// for.
const AIReviewAskView = kit.DiffHeader + "50-ai-review"

var (
	tFindBg       = theme.Declare("review.finding.bg", "bg.raised")
	tFindLine     = theme.Declare("review.finding.line", "line.strong")
	tFindWhere    = theme.Declare("review.finding.where", "cyan")
	tFindReviewer = theme.Declare("review.reviewer", "cyan")
)

// AIReview is the second opinion, a cross-model review of a session's change: its commands, options and the diff's column.
// Reviews run on the session host (hostapi.Host.AIReview); findings are session state.
type AIReview struct {
	kit.Disposer
	ConfigDir string // the user's config directory, for their prompts
	h         plugin.Host

	filter    string // a severity the cards are narrowed to, or ""
	dismissed bool   // dismissed findings are shown too
	busy      work.Busy
	asked     map[core.SessionID]bool // a review asked for and not answered yet
}

func (x *AIReview) Manifest() plugin.Manifest { return plugin.Manifest{ID: "ai-review"} }

func (x *AIReview) Activate(_ context.Context, h plugin.Host) error {
	x.Add(h.Contribute(registry.Busy{Name: "aireview", Busy: x.busy.Busy}))
	x.h = h
	x.Add(h.Option(registry.OptionSpec{Name: "review.ai.provider", Type: registry.String, Choices: kit.ProviderChoices(h), Default: "auto",
		Scopes: registry.ScopeUser,
		Help:   "The provider a second opinion comes from, by name; auto, another signed-in provider than the session agent's, else its own."}))
	x.Add(h.Option(registry.OptionSpec{Name: "review.ai.model", Type: registry.String, Default: "default", Choices: func() []string { return []string{"default"} },
		Scopes: registry.ScopeUser, Help: "The model a second opinion runs on: default, its provider's (the session agent's own, on its provider); or a model's name, on the session agent's provider unless one is picked."}))
	x.Add(h.Contribute(registry.ShipGate{Name: "ai-review", Title: "Second opinion", Order: 60, Check: x.shipGate}))
	for _, c := range x.commands() {
		x.Add(h.Command(c))
	}
	x.Add(h.View(AIReviewView, aiReviewView{x}))
	x.Add(h.View(AIReviewAskView, aiAskView{x}))
	return nil
}

func (x *AIReview) commands() []registry.Command {
	has := func(a registry.Args) bool {
		_, err := x.client(a)
		return err == nil
	}
	finding := func(fn func(ctx context.Context, se core.SessionState, f core.Finding, a registry.Args) error) func(registry.Ctx, registry.Args) error {
		return func(ctx registry.Ctx, a registry.Args) error {
			se, err := x.session(a)
			if err != nil {
				return err
			}
			f, ok := se.Finding(a.String("finding"))
			if !ok {
				return fmt.Errorf("no finding %q", a.String("finding"))
			}
			return fn(ctx, se, f, a)
		}
	}
	return []registry.Command{
		{ID: "review.ai.run", Grant: string(plugin.CapAgentPrompt), Title: "Get a second opinion on the change of session {id} (the one in front by default): another agent reads what changed since the last one, or all of it with {full}",
			Available: has, Args: []registry.Arg{registry.BoolArg("full"), registry.StringArg("id")}, Run: func(_ registry.Ctx, a registry.Args) error { return x.run(a) }},
		{ID: "review.ai.thread.new", Grant: string(plugin.CapAgentPrompt), Title: "Turn the second opinion's {finding} into a thread on its line, for the session's agent to answer", Available: has,
			Args: []registry.Arg{registry.StringArg("finding"), registry.StringArg("id")}, Run: finding(func(ctx context.Context, se core.SessionState, f core.Finding, _ registry.Args) error {
				return x.thread(ctx, se, f, false)
			})},
		{ID: "review.ai.fix", Grant: string(plugin.CapAgentPrompt), Title: "Ask the session's agent to fix the second opinion's {finding}, in a thread on its line", Available: has,
			When: core.OwnsChanges,
			Args: []registry.Arg{registry.StringArg("finding"), registry.StringArg("id")}, Run: finding(func(ctx context.Context, se core.SessionState, f core.Finding, _ registry.Args) error {
				return x.thread(ctx, se, f, true)
			})},
		{ID: "review.ai.dismiss", Grant: registry.Open, Title: "Dismiss the second opinion's {finding}, or bring it back with {dismissed} false", Available: has,
			Args: []registry.Arg{registry.AnyArg("dismissed"), registry.StringArg("finding"), registry.StringArg("id")}, Run: finding(func(_ context.Context, se core.SessionState, f core.Finding, a registry.Args) error {
				f.Dismissed = true
				if v, ok := a["dismissed"].(bool); ok {
					f.Dismissed = v
				}
				return x.setFinding(se, f)
			})},
		{ID: "review.ai.project.add", Grant: string(plugin.CapSessionControl), Title: "Add the repo the second opinion's {finding} is about to the session", Available: has,
			Args: []registry.Arg{registry.StringArg("finding"), registry.StringArg("id")}, Run: finding(func(ctx context.Context, se core.SessionState, f core.Finding, _ registry.Args) error {
				if f.Repo == "" {
					return errors.New("the finding names no other repo")
				}
				return x.h.Run(ctx, "session.repo.add", registry.Args{"id": string(se.ID), "repo": f.Repo})
			})},
		{ID: "review.ai.open", Grant: registry.Open, Title: "Show the second opinion's {finding} at its line in the diff",
			Args: []registry.Arg{registry.StringArg("finding"), registry.StringArg("id")}, Run: finding(func(ctx context.Context, se core.SessionState, f core.Finding, _ registry.Args) error {
				if f.File == "" {
					return errors.New("the finding names no file")
				}
				return x.h.Run(ctx, "diff.open", kit.DiffArgs(se, f.Project, f.File, f.Line))
			})},
		{ID: "review.ai.filter", Grant: registry.Open, Title: "Show only the second opinion's findings of {severity}, or all of them again",
			Args: []registry.Arg{registry.StringArg("severity")}, Run: func(_ registry.Ctx, a registry.Args) error {
				s := a.String("severity")
				if s == x.filter {
					s = ""
				}
				x.filter = s
				return nil
			}},
		{ID: "review.ai.dismissed.toggle", Grant: registry.Open, Title: "Show or hide the second opinion's dismissed findings",
			Args: registry.NoArgs, Run: func(registry.Ctx, registry.Args) error { x.dismissed = !x.dismissed; return nil }},
		{ID: "review.ai.prompt.edit", Grant: registry.Open, Title: "Edit the second opinion's prompt: your agents/ai-review.md, made from the built-in one the first time",
			Args: registry.NoArgs, Run: func(ctx registry.Ctx, _ registry.Args) error {
				path := x.promptPath()
				if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
					p, _ := packs.Get(hostapi.AIReviewPack)
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						return err
					}
					if err := os.WriteFile(path, []byte(p.Text), 0o644); err != nil {
						return err
					}
				}
				return x.h.Run(ctx, "editor.open", registry.Args{"path": path})
			}},
	}
}

func (x *AIReview) Deactivate(ctx context.Context) error {
	x.busy.Wait()
	return x.Disposer.Deactivate(ctx)
}

// aiReviewView is the column, shown for a diff in a session.
type aiReviewView struct{ x *AIReview }

func (v aiReviewView) Build(vc uireg.ViewCtx) ui.Node {
	return &ui.Func{Key: "ai-review", Fn: func(c *ui.Ctx) { v.x.view(c, vc.Instance, vc.Width) }}
}

func (v aiReviewView) Shown(root string) bool {
	se, _, ok := kit.SessionAt(v.x.h.State(), root)
	return ok && registry.Can(v.x.h, se.Kind, core.OwnsChanges) && v.x.asksFor(se)
}

func (v aiReviewView) Title(string) string { return "Second opinion" }

// asksFor says a second opinion's been asked for in session se: one's run, or is on its way.
func (x *AIReview) asksFor(se core.SessionState) bool {
	_, ran := se.LastAIReview()
	return ran || x.asked[se.ID]
}

// aiAskView is Get a second opinion in the diff's header, for a session's change no second opinion's been asked of.
type aiAskView struct{ x *AIReview }

func (v aiAskView) Build(vc uireg.ViewCtx) ui.Node {
	return &ui.Func{Key: "ai-ask", Fn: func(c *ui.Ctx) { v.x.askButton(c, vc.Instance) }}
}

func (v aiAskView) Shown(root string) bool {
	se, _, ok := kit.SessionAt(v.x.h.State(), root)
	if !ok || !registry.Can(v.x.h, se.Kind, core.OwnsChanges) || v.x.asksFor(se) {
		return false
	}
	gs := kit.Git(v.x.h).Tree(root).State()
	return gs != nil && len(gs.Files(gitx.Changed)) > 0
}

// askButton asks for a second opinion on the change at root; its column shows from then.
func (x *AIReview) askButton(c *ui.Ctx, root string) {
	se, _, ok := kit.SessionAt(x.h.State(), root)
	if !ok {
		return
	}
	args := registry.Args{"id": string(se.ID)}
	c.Row("ask", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(8, 4), Main: ui.End}, func(c *ui.Ctx) {
		if widget.Button(c, "run", "Get a second opinion", widget.ButtonOpts{Ghost: true, Help: findHelp, Disabled: !x.h.Available("review.ai.run", args)}) {
			kit.RunOrNotify(x.h, "ship", "review.ai.run", args)
		}
	})
}

// promptPath is the user's own AI review prompt, which overrides the built-in pack.
func (x *AIReview) promptPath() string {
	return filepath.Join(x.ConfigDir, "agents", hostapi.AIReviewPack+".md")
}

// session is the session {id}, or the one in front.
func (x *AIReview) session(a registry.Args) (core.SessionState, error) {
	return sessionkit.SessionFrom(x.h, a)
}

func (x *AIReview) client(a registry.Args) (hostapi.ShipCalls, error) {
	if _, err := x.session(a); err != nil {
		return nil, err
	}
	return sessionkit.ShipCalls(x.h)
}

// run asks the session host for a review, with the user's prompt when they have one.
func (x *AIReview) run(a registry.Args) error {
	se, err := x.session(a)
	if err != nil {
		return err
	}
	c, err := x.client(a)
	if err != nil {
		return err
	}
	opt := func(name string) string {
		s, _ := registry.Option[string](x.h.Options(), name, registry.At{})
		return s
	}
	if x.asked[se.ID] {
		return nil
	}
	req := hostapi.AIReviewReq{Session: se.ID, Provider: kit.BlankIfDefault(opt("review.ai.provider"), "auto"), Model: kit.BlankIfDefault(opt("review.ai.model"), "default"),
		Full: a.Bool("full")}
	if b, err := os.ReadFile(x.promptPath()); err == nil {
		p, err := packs.FromText(string(b), hostapi.AIReviewPack)
		if err != nil {
			return fmt.Errorf("%s: %w", x.promptPath(), err)
		}
		req.Pack = p.Text
	}
	if x.asked == nil {
		x.asked = map[core.SessionID]bool{}
	}
	x.asked[se.ID] = true
	x.busy.Go(func() {
		_, err := c.AIReview(context.Background(), req)
		x.h.Do(func() { delete(x.asked, se.ID) })
		x.h.Redraw()
		if err != nil {
			x.h.Notify(core.Notice{ID: "review.ai", Severity: core.SevError, Text: "Second opinion: " + err.Error()})
		}
	})
	return nil
}

func (x *AIReview) setFinding(se core.SessionState, f core.Finding) error {
	c, err := sessionkit.ShipCalls(x.h)
	if err != nil {
		return err
	}
	x.busy.Go(func() {
		if err := c.SetFindings(core.FindingsRecorded{Session: se.ID, Findings: []core.Finding{f}}); err != nil {
			kit.NotifyError(x.h, "review.ai", err, false)
		}
	})
	return nil
}

// thread hands a finding to the session's agent as a thread on its line: to answer, or to fix.
func (x *AIReview) thread(ctx context.Context, se core.SessionState, f core.Finding, fix bool) error {
	if f.Thread != "" {
		return x.h.Run(ctx, "request.open", registry.Args{"thread": string(f.Thread)})
	}
	who := "A second opinion"
	if r, ok := reviewOf(se, f); ok {
		who = "A second opinion from " + reviewerLabel(r)
	}
	kind := f.Severity
	if f.Category != "" {
		kind += ", " + f.Category
	}
	body := fmt.Sprintf("%s found (%s): **%s**", who, kind, f.Title)
	if f.Body != "" {
		body += "\n\n" + f.Body
	}
	if fix {
		body += "\n\nFix it, then reply here with what you changed."
	} else {
		body += "\n\nIs it right? Answer here before changing anything."
	}
	a := registry.Args{"id": string(se.ID), "title": f.Title, "body": body, "severity": f.Severity, "finding": f.ID}
	if path := findingPath(se, f); path != "" {
		a["file"], a["line"] = path, max(f.Line, 1)
	}
	return x.h.Run(ctx, "request.comment", a)
}

// findingPath is the file a finding is about.
func findingPath(se core.SessionState, f core.Finding) string {
	if f.File == "" {
		return ""
	}
	for _, p := range se.Projects {
		if p.Name == f.Project {
			return filepath.Join(p.Dir, filepath.FromSlash(f.File))
		}
	}
	if p, ok := se.Primary(); ok {
		return filepath.Join(p.Dir, filepath.FromSlash(f.File))
	}
	return ""
}

func reviewOf(se core.SessionState, f core.Finding) (core.AIReview, bool) {
	i := slices.IndexFunc(se.AIReviews, func(r core.AIReview) bool { return r.ID == f.Review })
	if i < 0 {
		return core.AIReview{}, false
	}
	return se.AIReviews[i], true
}

// reviewerLabel is a review's provider and model: "codex · gpt-5".
func reviewerLabel(r core.AIReview) string {
	if r.Model == "" {
		return r.Provider
	}
	return r.Provider + " · " + r.Model
}

// hasRepo reports whether the session has a project of the repo a finding names.
func hasRepo(se core.SessionState, repo string) bool {
	return slices.ContainsFunc(se.Projects, func(p core.Project) bool {
		return p.Name == repo || filepath.Base(p.Repo) == repo || filepath.Base(p.Dir) == repo
	})
}

const findHelp = "files/ai-review"

// view is the column: the review's header and severity chips, its findings worst first, and the reviewer's foot.
func (x *AIReview) view(c *ui.Ctx, root string, width float32) {
	th := c.Theme()
	se, _, inSession := kit.SessionAt(x.h.State(), root)
	last, reviewed := se.LastAIReview()
	c.Column("ai-review", ui.Style{W: ui.Flex(1), H: ui.Flex(1), Role: ui.RoleRegion, Label: "Second opinion", Help: findHelp}, func(c *ui.Ctx) {
		c.Row("head", ui.Style{W: ui.Flex(1), H: ui.Px(32), Pad: ui.PadXY(12, 0), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
			c.Text("k", "SECOND OPINION", widget.KickerFont(th.C(theme.FgFaint)))
			if reviewed {
				widget.Chip(c, "who", reviewerLabel(last), th.C(tFindReviewer), findHelp+"#reviewer")
			}
			c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
			if s := last.Since(); s != "" {
				c.Text("since", "since "+s, widget.MonoFont(10, th.C(theme.FgGhost)))
			}
		})
		widget.Rule(c, "rule")
		var shown []core.Finding
		count := map[string]int{}
		gone := 0
		for _, f := range se.SortedFindings() {
			if f.Dismissed {
				gone++
			} else {
				count[f.Severity]++
			}
			if (!f.Dismissed || x.dismissed) && (x.filter == "" || f.Severity == x.filter) {
				shown = append(shown, f)
			}
		}
		if len(count) > 0 || gone > 0 {
			c.Row("counts", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 10, R: 12, T: 8}, Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
				for _, s := range core.Severities {
					n := count[s]
					if n == 0 {
						continue
					}
					label := fmt.Sprintf("%d %s", n, strings.ToUpper(prui.SeverityShort(s)))
					if widget.ToggleChip(c, s, label, x.filter == s, widget.ToggleChipOpts{Tone: prui.SeverityTone(th, s), Help: findHelp + "#severity",
						Tooltip: "Show only these"}) != (x.filter == s) {
						kit.RunOrNotify(x.h, "ship", "review.ai.filter", registry.Args{"severity": s})
					}
				}
				c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
				if gone > 0 {
					label := fmt.Sprintf("%d dismissed", gone)
					if widget.Clickable(c, "dismissed", ui.Style{Dir: ui.Row, Label: label, Tooltip: "Show or hide them", Help: findHelp + "#dismiss"}, func(c *ui.Ctx) {
						fg := th.C(theme.FgFaint)
						if x.dismissed {
							fg = th.C(theme.Fg)
						}
						c.Text("t", label, widget.UIFont(11, fg))
					}).Clicked {
						kit.RunOrNotify(x.h, "ship", "review.ai.dismissed.toggle", nil)
					}
				}
			})
		}
		c.Column("cards", ui.Style{W: ui.Flex(1), H: ui.Flex(1), ScrollY: true, Pad: ui.Insets{B: 10}}, func(c *ui.Ctx) {
			note := ""
			switch {
			case !inSession:
				note = "A second opinion is on a session's change: this repo isn't one's."
			case reviewed && last.Running:
				note = services.ProviderTitle(x.h, last.Provider) + " is reviewing the change…"
			case !reviewed:
				note = "No second opinion yet. Get one asks another agent to read this change; it changes nothing."
			case last.Error != "":
				note = "The review failed: " + last.Error
			case len(se.Findings) == 0:
				note = "No findings."
			}
			if note != "" {
				c.Row("note", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(12, 10)}, func(c *ui.Ctx) {
					widget.Rich(c, "t", []widget.Span{{Text: note}}, width-24, widget.UIFont(11.5, th.C(theme.FgFaint)), widget.RichOpts{})
				})
			}
			for _, f := range shown {
				x.card(c, se, f, width-42)
			}
		})
		widget.Rule(c, "foot.rule")
		c.Column("foot", ui.Style{W: ui.Flex(1), Pad: ui.PadXY(12, 10), Gap: 8}, func(c *ui.Ctx) {
			c.Row("who", ui.Style{W: ui.Flex(1), Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
				c.Text("k", "REVIEWER", widget.KickerFont(th.C(theme.FgFaint)))
				c.Box("gap", ui.Style{W: ui.Flex(1)}, nil)
				what := "another agent, if one's signed in"
				if v, ok := registry.Option[string](x.h.Options(), "review.ai.provider", registry.At{}); ok && v != "auto" {
					what = services.ProviderTitle(x.h, v)
				}
				c.Text("what", what, widget.MonoFont(10, th.C(theme.FgGhost)))
			})
			c.Row("acts", ui.Style{Gap: 8, Cross: ui.Center}, func(c *ui.Ctx) {
				label := "Get a second opinion"
				if reviewed {
					label = "Ask again"
				}
				args := registry.Args{"id": string(se.ID)}
				if widget.Button(c, "run", label, widget.ButtonOpts{Help: findHelp + "#reviewer", Busy: last.Running || x.asked[se.ID], BusyLabel: "Reviewing",
					Disabled: !inSession || !x.h.Available("review.ai.run", args)}) {
					if err := x.h.Run(context.Background(), "review.ai.run", args); err != nil {
						x.h.Log().Warn("ai review", "err", err)
					}
				}
				if widget.Button(c, "prompt", "Prompt…", widget.ButtonOpts{Ghost: true, Help: findHelp + "#prompt"}) {
					if err := x.h.Run(context.Background(), "review.ai.prompt.edit", nil); err != nil {
						x.h.Log().Warn("ai review", "err", err)
					}
				}
			})
		})
	})
}

// card is one finding: its severity and category, title, place (a click shows it in the diff), body and actions.
func (x *AIReview) card(c *ui.Ctx, se core.SessionState, f core.Finding, width float32) {
	th := c.Theme()
	tone := prui.SeverityTone(th, f.Severity)
	fg, title := th.C(theme.FgFaint), th.C(theme.Fg)
	if f.Dismissed {
		title = th.C(theme.FgFaint)
	}
	run := func(cmd string, more registry.Args) {
		a := registry.Args{"id": string(se.ID), "finding": f.ID}
		for k, v := range more {
			a[k] = v
		}
		if err := x.h.Run(context.Background(), cmd, a); err != nil {
			kit.NotifyError(x.h, "review.ai", err, true)
		}
	}
	c.Box(f.ID, ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 10, R: 10, T: 8}}, func(c *ui.Ctx) {
		c.Row("card", ui.Style{W: ui.Flex(1), Fill: th.C(tFindBg), Stroke: th.C(tFindLine), Border: 1, Radius: 7, Clip: true, Role: ui.RoleGroup,
			Label: f.Severity + ": " + f.Title, Help: findHelp + "#findings"}, func(c *ui.Ctx) {
			c.Box("edge", ui.Style{W: ui.Px(2), H: ui.Flex(1), Fill: tone, Float: &ui.Float{Fill: true}}, nil)
			c.Column("in", ui.Style{W: ui.Flex(1), Pad: ui.Insets{L: 12, R: 10, T: 9, B: 9}, Gap: 4}, func(c *ui.Ctx) {
				c.Row("kicker", ui.Style{Gap: 6, Cross: ui.Center}, func(c *ui.Ctx) {
					widget.Chip(c, "sev", prui.SeverityShort(f.Severity), tone, findHelp+"#severity")
					if f.Category != "" {
						widget.Chip(c, "cat", f.Category, th.C(theme.FgMuted), findHelp+"#findings")
					}
				})
				widget.Rich(c, "title", []widget.Span{{Text: f.Title}}, width, widget.UIFont(12.5, title), widget.RichOpts{})
				if w := f.Where(); w != "" {
					if widget.Clickable(c, "where", ui.Style{Dir: ui.Row, Label: w, Tooltip: "Show it in the diff", Help: findHelp + "#findings"}, func(c *ui.Ctx) {
						c.Text("t", w, widget.MonoFont(10.5, th.C(tFindWhere)))
					}).Clicked {
						run("review.ai.open", nil)
					}
				}
				if f.Body != "" {
					widget.Rich(c, "body", markdown.Spans(f.Body), width, widget.UIFont(11.5, fg), widget.RichOpts{})
				}
				c.Row("acts", ui.Style{Gap: 6, Pad: ui.Insets{T: 3}, Cross: ui.Center}, func(c *ui.Ctx) {
					if f.Dismissed {
						if widget.Button(c, "restore", "Restore", widget.ButtonOpts{Ghost: true, Help: findHelp + "#dismiss"}) {
							run("review.ai.dismiss", registry.Args{"dismissed": false})
						}
						return
					}
					switch {
					case f.Repo != "" && !hasRepo(se, f.Repo):
						if widget.Button(c, "add", "Add project", widget.ButtonOpts{Help: findHelp + "#actions"}) {
							run("review.ai.project.add", nil)
						}
					case f.Thread != "":
						label := "Thread · open"
						if t, ok := se.Thread(f.Thread); ok && !t.Open() {
							label = "Thread · " + string(t.Status)
						}
						if widget.Button(c, "thread", label, widget.ButtonOpts{Help: findHelp + "#actions"}) {
							run("review.ai.thread.new", nil)
						}
					default:
						if widget.Button(c, "thread", "→ Thread", widget.ButtonOpts{Help: findHelp + "#actions"}) {
							run("review.ai.thread.new", nil)
						}
						if x.h.Available("review.ai.fix", nil) && widget.Button(c, "fix", "Fix", widget.ButtonOpts{Ghost: true, Help: findHelp + "#actions"}) {
							run("review.ai.fix", nil)
						}
					}
					if widget.Button(c, "dismiss", "Dismiss", widget.ButtonOpts{Ghost: true, Help: findHelp + "#dismiss"}) {
						run("review.ai.dismiss", nil)
					}
				})
				uireg.DrawThreadFeet(x.h, c, string(se.ID), f.ID, uireg.ThreadInFinding, width)
			})
		})
	})
}

// shipGate is the second opinion as a "before this ships" gate: up to you until one runs, then met once every high and
// critical finding is dealt with.
func (x *AIReview) shipGate(id string) registry.Gate {
	se, ok := x.h.Session(core.SessionID(id))
	if !ok {
		return registry.Gate{}
	}
	s := se.Snapshot()
	pass, label := s.AIReviewGate()
	r, ran := s.LastAIReview()
	switch {
	case !ran:
		return registry.Gate{State: registry.GateOptional, Note: "optional", Action: "Review", Command: "review.ai.run", Args: registry.Args{"id": id}}
	case r.Running:
		return registry.Gate{State: registry.GatePending, Note: label}
	case pass:
		return registry.Gate{State: registry.GatePass, Note: label}
	}
	return registry.Gate{State: registry.GateWarn, Note: label}
}
