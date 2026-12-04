// Package github is GitHub in the app: its code host (raising, reading and merging pull requests, review requests) and
// the mirror of a session's pull request reviews into its threads.
package github

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/liamg/oriel/core"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/liamg/oriel/app/kit"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/internal/words"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
)

// Host is GitHub as a code host, built in on the user's own token: one GraphQL search per list for the Reviews
// page, the REST calls for a PR in full, reviews and reactions, GitHub's pull/N/head to check one out, and the search
// the GitHub service offers, and a project's PR raised, read and merged.
type Host struct {
	kit.Disposer
	// Client is the GitHub client its calls go through; GitHub's API with the user's token if nil (gh.Clients).
	Client  func(dir string, env []string) gh.Client
	h       plugin.Host
	clients gh.Clients
	trust   trust
}

// The options saying whose review comments the agent may read.
const (
	trustedOrgsOption  = "github.trusted_orgs"
	trustedUsersOption = "github.trusted_users"
)

var (
	githubPRPath = regexp.MustCompile(`^/[^/]+/[^/]+/pull/\d+`)
	githubPath   = regexp.MustCompile(`^/?([^/]+/[^/]+?)(?:\.git)?/?$`)
)

func (x *Host) Manifest() plugin.Manifest { return plugin.Manifest{ID: "github-host"} }

func (x *Host) Activate(_ context.Context, h plugin.Host) error {
	x.h = h
	x.clients = gh.Clients{Client: x.Client, HTTP: h.Net}
	x.Add(h.Contribute(registry.CodeHost{Name: "github", Title: "GitHub", Icon: "pullrequest", Order: 10,
		Sites: []registry.Site{{Host: "github.com", Secret: "GITHUB_TOKEN", Aliases: []string{"ssh.github.com"}}}, Path: githubPath, Takes: githubPRPath,
		Setup: registry.SiteSetup{Secret: "GITHUB_TOKEN", TokenURL: "https://{host}/settings/tokens/new?scopes=repo,read:org&description=Oriel",
			TokenHelp: "Oriel uses gh's login when gh is installed (gh auth login --hostname {host}). Otherwise, a classic token with the repo and read:org scopes.",
			Probe:     x.probe},
		Tokens: registry.TokenSources{Env: []string{"GH_TOKEN", "GITHUB_TOKEN"}, HostedEnv: []string{"GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"},
			Command: []string{"gh", "auth", "token", "--hostname", "{host}"}, Optional: true},
		CLIConfig: registry.CLIConfig{Path: "gh/hosts.yml"},
		Requested: x.requested, Authored: x.authored, Lookup: x.lookup, Timeline: x.timeline, Checkout: githubCheckout, Submit: x.submit, React: x.react, Unreact: x.unreact,
		ForBranch: x.forBranch, Create: x.create, Edit: x.edit, Ready: x.ready, RequestReviewers: x.reviewers, Rerequest: x.rerequest, Checks: x.checks, People: x.people,
		MergeMethods: x.mergeMethods, Blockers: x.blockers, Merge: x.merge, Threads: x.threads, Reply: x.reply, Resolve: x.resolve,
		Reactions: githubReactions, ReactNote: x.reactNote,
		Template: githubTemplate, Owners: githubOwners, Allowance: x.allowance}))
	for _, t := range x.gatewayTools() {
		x.Add(h.Contribute(t))
	}
	x.Add(h.Option(registry.OptionSpec{Name: trustedOrgsOption, Section: "git", Type: registry.List, Default: []string{}, Scopes: registry.ScopeUser,
		Help: "GitHub orgs whose members' review comments the agent may read. Text from anyone else is hidden from it. Empty: the repository's owner."}))
	x.Add(h.Option(registry.OptionSpec{Name: trustedUsersOption, Section: "git", Type: registry.List, Default: []string{}, Scopes: registry.ScopeUser,
		Help: "GitHub logins whose review comments the agent may read, beside the trusted orgs' members."}))
	return nil
}

// allowance is what GitHub's answers have said is left of its rate limits: REST's requests, GraphQL's points.
func (x *Host) allowance(context.Context) ([]registry.Allowance, error) {
	var out []registry.Allowance
	for _, l := range x.clients.Limits() {
		out = append(out, registry.Allowance{Name: l.Resource, Limit: l.Limit, Remaining: l.Remaining, Reset: l.Reset})
	}
	return out, nil
}

// on is the client for a GitHub server, with its token, else the one found for it.
func (x *Host) on(ctx context.Context, s registry.Site) gh.Client {
	return x.clients.On(ctx, "", nil, s.Host, x.token(s))
}

// authored are the open pull requests the site's user wrote.
func (x *Host) authored(ctx context.Context, s registry.Site) ([]registry.ReviewRequest, error) {
	found, err := x.on(ctx, s).SearchPRs(ctx, gh.SearchMine)
	if err != nil {
		return nil, err
	}
	out := make([]registry.ReviewRequest, 0, len(found))
	for _, f := range found {
		out = append(out, registry.ReviewRequest{URL: f.URL, Repo: f.Repo, Number: f.Number, Title: f.Title, Author: f.Author, Draft: f.Draft,
			Opened: f.Created, Updated: f.Updated})
	}
	return out, nil
}

// probe says hostname is a GitHub Enterprise server: its /api/v3/meta answers GitHub's JSON with no token.
func (x *Host) probe(ctx context.Context, hostname string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://"+hostname+"/api/v3/meta", nil)
	if err != nil {
		return false, err
	}
	resp, err := x.h.Net().Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()
	var meta struct {
		Installed *bool `json:"verifiable_password_authentication"`
	}
	return resp.StatusCode == 200 && json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&meta) == nil && meta.Installed != nil, nil
}

func (x *Host) requested(ctx context.Context, s registry.Site) ([]registry.ReviewRequest, error) {
	queue, err := x.on(ctx, s).ReviewQueue(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]registry.ReviewRequest, 0, len(queue))
	for _, a := range queue {
		r := registry.ReviewRequest{URL: a.URL, Repo: a.Repo, Number: a.Number, Title: a.Title, Author: a.Author, Draft: a.Draft, Asked: a.Asked,
			Since: a.Since, Adds: a.Additions, Dels: a.Deletions, Files: a.Files, CI: ciWord(a.CI), Base: a.Base, Head: a.Head,
			Opened: a.Created, Updated: a.Updated}
		for _, who := range a.Reviewers {
			if slices.ContainsFunc(a.Reviews, func(rv gh.Review) bool { return rv.User == who && rv.State == gh.ReviewStale }) {
				continue // asked again after approving: one row, the stale approval
			}
			if strings.Contains(who, "/") {
				who = "@" + who
			}
			r.Reviewers = append(r.Reviewers, registry.PRReviewer{Login: who, State: "requested"})
		}
		for _, rv := range a.Reviews {
			r.Reviewers = append(r.Reviewers, registry.PRReviewer{Login: rv.User, State: reviewWord(rv.State)})
		}
		if a.Via != "" {
			r.Via = "@" + a.Via
		}
		switch {
		case a.Requested && a.Answered: // reviewed, or commented in the conversation, since asked: the author's move
			r.State = reviewWord(a.Mine)
		case a.Requested && a.Mine == "":
			r.State = registry.ReviewNew
		case a.Requested:
			r.State = registry.ReviewReRequested
		case a.Mine == gh.ReviewChangesRequested:
			r.State = registry.ReviewChanges
		case a.Mine == gh.ReviewApproved:
			r.State = registry.ReviewApproved
		default:
			r.State = registry.ReviewCommented
		}
		if r.State == registry.ReviewApproved && a.Since > 0 {
			r.State = registry.ReviewStale
		}
		out = append(out, r)
	}
	return out, nil
}

// reviewWord is a GitHub review's state as a reviewer's is said: "approved", "stale", "changes" or "commented".
func reviewWord(state string) registry.ReviewState {
	return cmp.Or(map[string]registry.ReviewState{gh.ReviewApproved: registry.ReviewApproved, gh.ReviewStale: registry.ReviewStale,
		gh.ReviewChangesRequested: registry.ReviewChanges}[state], registry.ReviewCommented)
}

// ciWord is a check state as a review request says it.
func ciWord(state string) registry.CheckState {
	switch state {
	case gh.CheckPass:
		return registry.CheckOK
	case gh.CheckFail:
		return registry.CheckFailed
	case gh.CheckPending:
		return registry.CheckRunning
	case gh.CheckSkipped:
		return registry.CheckSkipped
	}
	return ""
}

func (x *Host) lookup(ctx context.Context, s registry.Site, url string) (registry.ReviewDetail, error) {
	repo, n, err := gh.ParsePR(url)
	if err != nil {
		return registry.ReviewDetail{}, err
	}
	p, err := readPR(ctx, x.on(ctx, s), repo, n)
	if err != nil {
		return registry.ReviewDetail{}, err
	}
	d := registry.ReviewDetail{Request: registry.ReviewRequest{URL: cmp.Or(p.URL, url), Repo: repo.String(), Number: n, Title: p.Title, Author: p.Author,
		Draft: p.Draft, Adds: p.Additions, Dels: p.Deletions, Files: p.ChangedFiles}, Base: p.Base, Head: p.Head, Commit: p.HeadSHA, Labels: p.Labels, Body: p.Body,
		Clone: "https://github.com/" + repo.String() + ".git", State: core.PRState(p.State)}
	if p.Merged {
		d.State = core.PRMerged
	}
	if p.Mergeable != nil {
		d.Mergeable = "conflicts"
		if *p.Mergeable {
			d.Mergeable = "yes"
			if p.MergeState == "behind" {
				d.Mergeable += " · behind " + p.Base
			}
		}
	}
	states := gh.ReviewStatesAt(p.Reviews, p.HeadSHA, p.Reviewers)
	for _, who := range p.Reviewers {
		if states[who] != gh.ReviewStale { // asked again after approving: one row, the stale approval
			d.Reviewers = append(d.Reviewers, registry.PRReviewer{Login: who, State: "requested"})
		}
	}
	var done []string
	for who := range states {
		done = append(done, who)
	}
	slices.Sort(done)
	for _, who := range done {
		d.Reviewers = append(d.Reviewers, registry.PRReviewer{Login: who, State: reviewWord(states[who])})
	}
	for _, f := range p.Files {
		d.Files = append(d.Files, registry.PRFileChange{Path: f.Path, Adds: f.Additions, Dels: f.Deletions})
	}
	for _, c := range p.Checks {
		d.Checks = append(d.Checks, CheckOf(c))
	}
	d.Events = prEvents(p)
	d.Reactions = reactionsOf(p.Reactions)
	return d, nil
}

// prInFull is a pull request in full, as a review shows it.
type prInFull struct {
	gh.PRDetails
	Files        []gh.PRFile
	Reviews      []gh.Review
	Checks       []gh.Check
	Commits      []gh.PRCommit
	Comments     []gh.IssueComment
	LineComments []gh.ReviewComment
	Reactions    gh.Reactions // the PR's own
}

// readPR reads a pull request in full: its details, files, reviews, the checks on its head, and its commits,
// comments and reactions when GitHub gives them.
func readPR(ctx context.Context, c gh.Client, repo gh.Repo, n int) (prInFull, error) {
	var out prInFull
	var err error
	if out.PRDetails, err = c.PRDetails(ctx, repo, n); err != nil {
		return prInFull{}, err
	}
	if out.Files, err = c.PRFiles(ctx, repo, n); err != nil {
		return prInFull{}, err
	}
	if out.Reviews, err = c.Reviews(ctx, repo, n); err != nil {
		return prInFull{}, err
	}
	if out.HeadSHA != "" {
		out.Checks, _ = c.Checks(ctx, repo, out.HeadSHA)
	}
	out.Commits, _ = c.PRCommits(ctx, repo, n)
	out.Comments, _ = c.IssueComments(ctx, repo, n)
	out.LineComments, _ = c.ReviewComments(ctx, repo, n)
	out.Reactions, _ = c.PRReactions(ctx, repo, n)
	return out, nil
}

// reactionsOf is GitHub's reactions as emoji and counts, in the order GitHub shows them.
func reactionsOf(r gh.Reactions) []registry.PRReaction {
	var out []registry.PRReaction
	for _, name := range gh.ReactionNames {
		if n := r[name]; n > 0 {
			out = append(out, registry.PRReaction{Emoji: gh.ReactionEmoji[name], Count: n})
		}
	}
	return out
}

// prEvents is a PR's history, oldest first: its commits, its reviews, and the comments in its conversation and on its
// lines. A review that only carries line comments is left to them.
func prEvents(p prInFull) []registry.PREvent {
	var out []registry.PREvent
	for _, c := range p.Commits {
		subject, _, _ := strings.Cut(c.Message, "\n")
		out = append(out, registry.PREvent{Kind: registry.PREventPush, Who: c.Author, At: c.Date, Text: subject, Ref: c.SHA})
	}
	for _, r := range p.Reviews {
		state := map[string]string{gh.ReviewApproved: "approved", gh.ReviewChangesRequested: "changes", gh.ReviewCommented: "commented",
			gh.ReviewDismissed: "dismissed"}[r.State]
		if state == "" || state == "commented" && strings.TrimSpace(r.Body) == "" {
			continue
		}
		out = append(out, registry.PREvent{Kind: registry.PREventReview, Who: r.User, At: r.Submitted, Text: r.Body, State: state, URL: r.URL})
	}
	for _, c := range p.Comments {
		out = append(out, registry.PREvent{Kind: registry.PREventComment, Who: c.User, At: c.Created, Text: c.Body, URL: c.URL,
			Reactions: reactionsOf(c.Reactions)})
	}
	for _, c := range p.LineComments {
		ref := c.Path
		if line := cmp.Or(c.Line, c.OriginalLine); line > 0 {
			ref = fmt.Sprintf("%s:%d", c.Path, line)
		}
		out = append(out, registry.PREvent{Kind: registry.PREventComment, Who: c.User, At: c.Created, Text: c.Body, Ref: ref, URL: c.URL,
			Reactions: reactionsOf(c.Reactions)})
	}
	slices.SortStableFunc(out, func(a, b registry.PREvent) int { return a.At.Compare(b.At) })
	return out
}

// timeline is a GitHub PR's history from its timeline: each commit a push, and each commit's checks, once they've all
// finished, a CI event at when the last did.
func (x *Host) timeline(ctx context.Context, s registry.Site, url string) ([]registry.PREvent, error) {
	repo, n, err := gh.ParsePR(url)
	if err != nil {
		return nil, err
	}
	events, err := x.on(ctx, s).PRTimeline(ctx, repo, n)
	if err != nil {
		return nil, err
	}
	var out []registry.PREvent
	for _, e := range events {
		out = append(out, timelineEvents(e, url)...)
	}
	slices.SortStableFunc(out, func(a, b registry.PREvent) int { return a.At.Compare(b.At) })
	return out, nil
}

// timelineEvents are a GitHub timeline event as a PR's events: none for one Oriel doesn't show, two for a commit
// whose checks have finished.
func timelineEvents(e gh.Event, url string) []registry.PREvent {
	kind := map[string]string{gh.EventOpened: registry.PREventOpened, gh.EventCommit: registry.PREventPush, gh.EventForcePushed: registry.PREventPush,
		gh.EventReview: registry.PREventReview, gh.EventComment: registry.PREventComment, gh.EventReady: registry.PREventReady,
		gh.EventDraft: registry.PREventDraft, gh.EventRenamed: registry.PREventRenamed, gh.EventClosed: registry.PREventClosed,
		gh.EventReopened: registry.PREventReopened, gh.EventMerged: registry.PREventMerged}[e.Type]
	if kind == "" {
		return nil
	}
	ev := registry.PREvent{Kind: kind, Who: e.Actor, At: e.At, Text: e.Text, Ref: e.SHA, URL: cmp.Or(e.URL, url)}
	if e.Type == gh.EventReview {
		ev.State = map[string]string{gh.ReviewApproved: "approved", gh.ReviewChangesRequested: "changes", gh.ReviewCommented: "commented",
			gh.ReviewDismissed: "dismissed"}[e.State]
		if ev.State == "" {
			return nil // pending: not submitted yet
		}
	}
	out := []registry.PREvent{ev}
	state := map[string]registry.CheckState{"SUCCESS": registry.CheckOK, "FAILURE": registry.CheckFailed, "ERROR": registry.CheckFailed}[e.CI]
	if e.Type == gh.EventCommit && state != "" {
		out = append(out, registry.PREvent{Kind: registry.PREventCI, At: cmp.Or(e.CIAt, e.At), State: string(state), Ref: e.SHA, Count: e.Failed,
			URL: strings.TrimSuffix(url, "/") + "/checks?sha=" + e.SHA})
	}
	return out
}

// submit posts the user's review of a GitHub PR, its comments on the lines they're about.
func (x *Host) submit(ctx context.Context, s registry.Site, url string, r registry.ReviewSubmit) error {
	event := map[string]string{registry.VerdictApprove: "APPROVE", registry.VerdictChanges: "REQUEST_CHANGES", registry.VerdictComment: "COMMENT"}[r.Event]
	if event == "" {
		return fmt.Errorf("no such review as %q", r.Event)
	}
	in := gh.ReviewInput{Event: event, Body: r.Body, Commit: r.Commit}
	for _, c := range r.Comments {
		side := "RIGHT"
		if c.Old {
			side = "LEFT"
		}
		in.Comments = append(in.Comments, gh.ReviewComment{Path: c.Path, Line: c.Line, OriginalLine: c.StartLine, Side: side, Body: c.Body})
	}
	repo, n, err := gh.ParsePR(url)
	if err != nil {
		return err
	}
	return x.on(ctx, s).SubmitReview(ctx, repo, n, in)
}

// react reacts to a GitHub PR with one of the emoji GitHub offers.
func (x *Host) react(ctx context.Context, s registry.Site, url, emoji string) error {
	name := gh.ReactionName(emoji)
	if name == "" {
		return fmt.Errorf("GitHub has no %s reaction", emoji)
	}
	repo, n, err := gh.ParsePR(url)
	if err != nil {
		return err
	}
	return x.on(ctx, s).ReactPR(ctx, repo, n, name)
}

func (x *Host) unreact(ctx context.Context, s registry.Site, url, emoji string) error {
	name := gh.ReactionName(emoji)
	if name == "" {
		return nil // never reacted with it: GitHub has no such reaction
	}
	repo, n, err := gh.ParsePR(url)
	if err != nil {
		return err
	}
	return x.on(ctx, s).UnreactPR(ctx, repo, n, name)
}

// githubCheckout is where a review fetches a GitHub PR from: the repo its URL names, and pull/N/head.
func githubCheckout(_ context.Context, _ registry.Site, url string) (registry.PRCheckout, error) {
	repo, n, err := gh.ParsePR(url)
	if err != nil {
		return registry.PRCheckout{}, err
	}
	return registry.PRCheckout{Remote: repo.String(), Ref: fmt.Sprintf("pull/%d/head", n)}, nil
}

// githubTemplate is the checkout's pull request template, in .github/, its root or docs/.
func githubTemplate(_ context.Context, dir string) (registry.PRTemplate, error) {
	body, file := gh.Template(dir)
	return registry.PRTemplate{Body: body, File: file}, nil
}

// githubOwners are the code owners CODEOWNERS names for files.
func githubOwners(_ context.Context, dir string, files []string) ([]string, error) {
	return gh.Owners(dir, files), nil
}

// CheckOf is a GitHub check as a code host tells it.
func CheckOf(c gh.Check) registry.Check {
	out := registry.Check{Name: c.Name, State: ciWord(c.State()), URL: c.URL, Started: c.Started, Completed: c.Completed}
	if out.State == registry.CheckRunning && c.Status != "in_progress" {
		out.State = registry.CheckQueued
	}
	return out
}

// prOf is a GitHub PR as a code host tells it.
func prOf(p *gh.PR) *registry.PR {
	if p == nil {
		return nil
	}
	return &registry.PR{Number: p.Number, ID: p.NodeID, Title: p.Title, Body: p.Body, URL: p.URL, Author: p.Author, State: core.PRState(p.State),
		Draft: p.Draft, Merged: p.Merged, Branch: p.Head, Base: p.Base, Head: p.SHA, Reviewers: p.Reviewers}
}

// ghPR is a code host's PR as gh takes it.
func ghPR(p registry.PR) *gh.PR {
	return &gh.PR{Number: p.Number, NodeID: p.ID, Title: p.Title, Body: p.Body, URL: p.URL, State: string(p.State), Draft: p.Draft, Merged: p.Merged,
		Head: p.Branch, Base: p.Base, SHA: p.Head}
}

// repo is the client and repo of a project's GitHub repo.
func (x *Host) repo(ctx context.Context, r registry.CodeRepo) (gh.Client, gh.Repo, error) {
	owner, name, ok := strings.Cut(r.Repo, "/")
	if !ok || owner == "" || name == "" {
		return nil, gh.Repo{}, fmt.Errorf("%s isn't a GitHub repo", cmp.Or(r.Repo, r.Remote))
	}
	return x.on(ctx, r.Site), gh.Repo{Owner: owner, Name: name}, nil
}

// number is a PR's number, refusing a PR without one.
func number(pr registry.PR) (int, error) {
	if pr.Number == 0 {
		return 0, errors.New("no pull request")
	}
	return pr.Number, nil
}

// token is the site's token, wherever Oriel found it; "" leaves gh to its own login.
func (x *Host) token(s registry.Site) string {
	if s.Secret == "" {
		return ""
	}
	v, _ := x.h.Secrets().Secret(s.Secret)
	return v
}

func (x *Host) forBranch(ctx context.Context, r registry.CodeRepo, branch string) (*registry.PR, error) {
	c, repo, err := x.repo(ctx, r)
	if err != nil {
		return nil, err
	}
	pr, err := c.PRForBranch(ctx, repo, head(r, repo, branch))
	return prOf(pr), err
}

// head names branch as GitHub's head: "owner:branch" when it's pushed to a fork, as a PR from a fork is raised.
func head(r registry.CodeRepo, repo gh.Repo, branch string) string {
	if fork, ok := forkOf(r, repo); ok {
		return fork.Owner + ":" + branch
	}
	return branch
}

// forkOf is the repo the branch is pushed to when that's another owner's than repo, as a fork is.
func forkOf(r registry.CodeRepo, repo gh.Repo) (gh.Repo, bool) {
	_, path, ok := registry.ParseRemote(r.Push)
	owner, name, _ := strings.Cut(strings.Trim(path, "/"), "/")
	name = strings.TrimSuffix(name, ".git")
	if !ok || owner == "" || name == "" || strings.EqualFold(owner, repo.Owner) {
		return gh.Repo{}, false
	}
	return gh.Repo{Owner: owner, Name: name}, true
}

func (x *Host) create(ctx context.Context, r registry.CodeRepo, n registry.NewPR) (*registry.PR, error) {
	c, repo, err := x.repo(ctx, r)
	if err != nil {
		return nil, err
	}
	pr, err := c.CreatePR(ctx, repo, gh.NewPR{Title: n.Title, Body: n.Body, Head: head(r, repo, n.Branch), Base: n.Base, Draft: n.Draft})
	return prOf(pr), err
}

func (x *Host) edit(ctx context.Context, r registry.CodeRepo, pr registry.PR, title, body string) (*registry.PR, error) {
	n, err := number(pr)
	if err != nil {
		return nil, err
	}
	c, repo, err := x.repo(ctx, r)
	if err != nil {
		return nil, err
	}
	out, err := c.EditPR(ctx, repo, n, title, body)
	return prOf(out), err
}

func (x *Host) ready(ctx context.Context, r registry.CodeRepo, pr registry.PR) error {
	if _, err := number(pr); err != nil {
		return err
	}
	c, repo, err := x.repo(ctx, r)
	if err != nil {
		return err
	}
	return c.MarkReady(ctx, repo, ghPR(pr))
}

func (x *Host) reviewers(ctx context.Context, r registry.CodeRepo, pr registry.PR, who []string) error {
	n, err := number(pr)
	if err != nil {
		return err
	}
	c, repo, err := x.repo(ctx, r)
	if err != nil {
		return err
	}
	return c.RequestReviewers(ctx, repo, n, who)
}

// rerequest asks a reviewer again: GitHub's request for reviewers re-requests one who has reviewed.
func (x *Host) rerequest(ctx context.Context, r registry.CodeRepo, pr registry.PR, who string) error {
	return x.reviewers(ctx, r, pr, []string{who})
}

func (x *Host) people(ctx context.Context, r registry.CodeRepo) ([]registry.Person, error) {
	c, repo, err := x.repo(ctx, r)
	if err != nil {
		return nil, err
	}
	ps, err := c.People(ctx, repo)
	out := make([]registry.Person, len(ps))
	for i, p := range ps {
		out[i] = registry.Person(p)
	}
	return out, err
}

// checks are the checks on the PR's branch (a fork's PR's: its head commit), the first failing Actions job's with its
// log's failing line.
func (x *Host) checks(ctx context.Context, r registry.CodeRepo, pr registry.PR) ([]registry.Check, error) {
	c, repo, err := x.repo(ctx, r)
	if err != nil {
		return nil, err
	}
	ref := pr.Branch
	if _, fork := forkOf(r, repo); fork && pr.Head != "" {
		ref = pr.Head // the branch is on the fork; repo's branch of that name, if any, is another's
	}
	cs, err := c.Checks(ctx, repo, ref)
	if err != nil {
		return nil, err
	}
	out := make([]registry.Check, 0, len(cs))
	told := false
	for _, ch := range cs {
		rc := CheckOf(ch)
		if !told && rc.State == registry.CheckFailed && ch.Actions {
			if log, err := c.Log(ctx, repo, ch); err == nil {
				rc.Detail = gh.FailLine(log)
			}
			told = true
		}
		out = append(out, rc)
	}
	return out, nil
}

func (x *Host) mergeState(ctx context.Context, r registry.CodeRepo, pr registry.PR) (gh.MergeState, error) {
	n, err := number(pr)
	if err != nil {
		return gh.MergeState{}, err
	}
	c, repo, err := x.repo(ctx, r)
	if err != nil {
		return gh.MergeState{}, err
	}
	return c.MergeState(ctx, repo, n)
}

func (x *Host) mergeMethods(ctx context.Context, r registry.CodeRepo, pr registry.PR) (registry.MergeMethods, error) {
	m, err := x.mergeState(ctx, r, pr)
	return registry.MergeMethods{Allowed: m.Methods, Default: m.Default}, err
}

// blockers are what GitHub says of merging now: unresolved review threads, changes still asked for, and the PR's
// mergeStateStatus. A draft, a conflict and missing required reviews GitHub refuses outright.
func (x *Host) blockers(ctx context.Context, r registry.CodeRepo, pr registry.PR) ([]registry.MergeBlocker, error) {
	m, err := x.mergeState(ctx, r, pr)
	if err != nil {
		return nil, err
	}
	var out []registry.MergeBlocker
	if m.Unresolved > 0 {
		out = append(out, registry.MergeBlocker{Kind: registry.BlockThreads, Count: m.Unresolved,
			Text: words.Counted(m.Unresolved, "reviewer comment") + " unresolved", URL: pr.URL + "/files"})
	}
	if len(m.Changes) > 0 {
		out = append(out, registry.MergeBlocker{Kind: registry.BlockChanges, Count: len(m.Changes),
			Text: strings.Join(m.Changes, ", ") + " asked for changes", URL: pr.URL})
	}
	if m.Draft {
		out = append(out, registry.MergeBlocker{Kind: registry.BlockDraft, Text: "it's a draft: mark it ready first", Hard: true})
	}
	if m.Mergeable == "CONFLICTING" {
		out = append(out, registry.MergeBlocker{Kind: registry.BlockConflicts, Text: "it conflicts with " + cmp.Or(pr.Base, "its base"), Hard: true})
	}
	switch {
	case m.Status == "BEHIND":
		out = append(out, registry.MergeBlocker{Kind: registry.BlockBehind, Text: "it's behind " + cmp.Or(pr.Base, "its base")})
	case m.Status == "BLOCKED" && m.Decision == "REVIEW_REQUIRED":
		out = append(out, registry.MergeBlocker{Kind: registry.BlockReviews, Text: "the reviews the branch needs aren't in", Hard: true, URL: pr.URL})
	}
	return out, nil
}

// merge merges at the head the user saw, then deletes the branch if asked.
func (x *Host) merge(ctx context.Context, r registry.CodeRepo, pr registry.PR, o registry.MergeOpts) error {
	n, err := number(pr)
	if err != nil {
		return err
	}
	c, repo, err := x.repo(ctx, r)
	if err != nil {
		return err
	}
	if err := c.MergePR(ctx, repo, n, gh.Merge{Method: o.Method, SHA: o.Head, Title: o.Title, Message: o.Body}); err != nil {
		return err
	}
	if !o.DeleteBranch || pr.Branch == "" {
		return nil
	}
	if fork, ok := forkOf(r, repo); ok {
		repo = fork // a fork's PR has its branch there
	}
	return c.DeleteBranch(ctx, repo, pr.Branch)
}
