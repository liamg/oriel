package github

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Transport makes one GitHub REST call: path is relative to the API's root ("repos/o/n/pulls?state=all"); in is
// sent as JSON (nil for none) and the answer decoded into out, or kept whole when out is a *string.
type Transport interface {
	Do(ctx context.Context, method, path string, in, out any) error
}

// API is a Client over GitHub's REST API (and one GraphQL mutation REST lacks).
type API struct{ T Transport }

var _ Client = API{}

// The REST shapes read, cut to what Oriel uses.
type restPR struct {
	Number  int    `json:"number"`
	NodeID  string `json:"node_id"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	HTMLURL string `json:"html_url"`
	State   string `json:"state"`
	Draft   bool   `json:"draft"`
	User    struct {
		Login string `json:"login"`
	} `json:"user"`
	MergedAt  *time.Time `json:"merged_at"`
	CreatedAt time.Time  `json:"created_at"`
	Head      struct {
		Ref  string `json:"ref"`
		SHA  string `json:"sha"`
		Repo *struct {
			Owner struct {
				Login string `json:"login"`
			} `json:"owner"`
		} `json:"repo"` // null once a fork is deleted
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
	Reviewers []struct {
		Login string `json:"login"`
	} `json:"requested_reviewers"`
	Teams []struct {
		Slug string `json:"slug"`
	} `json:"requested_teams"`
}

func (p restPR) pr(owner string) *PR {
	out := &PR{Number: p.Number, NodeID: p.NodeID, Title: p.Title, Author: p.User.Login, Body: p.Body, URL: p.HTMLURL, State: p.State, Draft: p.Draft,
		Merged: p.MergedAt != nil, Head: p.Head.Ref, SHA: p.Head.SHA, Base: p.Base.Ref, Created: p.CreatedAt}
	if p.Head.Repo != nil {
		out.HeadOwner = p.Head.Repo.Owner.Login
	}
	for _, r := range p.Reviewers {
		out.Reviewers = append(out.Reviewers, r.Login)
	}
	for _, t := range p.Teams {
		out.Reviewers = append(out.Reviewers, owner+"/"+t.Slug)
	}
	return out
}

func repoPath(r Repo, rest string) string {
	return "repos/" + url.PathEscape(r.Owner) + "/" + url.PathEscape(r.Name) + "/" + rest
}

func (a API) PRForBranch(ctx context.Context, repo Repo, branch string) (*PR, error) {
	var list []restPR
	owner, name, fork := strings.Cut(branch, ":")
	if fork {
		branch = name
	} else {
		owner = repo.Owner
	}
	q := url.Values{"head": {owner + ":" + branch}, "state": {"all"}, "per_page": {"20"}}
	if err := a.T.Do(ctx, "GET", repoPath(repo, "pulls?"+q.Encode()), nil, &list); err != nil {
		return nil, err
	}
	var best *restPR
	for i, p := range list {
		if p.Head.Ref != branch {
			continue
		}
		switch {
		case best == nil,
			p.State == "open" && best.State != "open",
			p.State == best.State && p.CreatedAt.After(best.CreatedAt):
			best = &list[i]
		}
	}
	if best == nil {
		return nil, nil
	}
	return best.pr(repo.Owner), nil
}

func (a API) CreatePR(ctx context.Context, repo Repo, pr NewPR) (*PR, error) {
	var out restPR
	in := map[string]any{"title": pr.Title, "body": pr.Body, "head": pr.Head, "base": pr.Base, "draft": pr.Draft}
	if err := a.T.Do(ctx, "POST", repoPath(repo, "pulls"), in, &out); err != nil {
		return nil, err
	}
	return out.pr(repo.Owner), nil
}

func (a API) EditPR(ctx context.Context, repo Repo, number int, title, body string) (*PR, error) {
	var out restPR
	if err := a.T.Do(ctx, "PATCH", repoPath(repo, fmt.Sprintf("pulls/%d", number)), map[string]any{"title": title, "body": body}, &out); err != nil {
		return nil, err
	}
	return out.pr(repo.Owner), nil
}

func (a API) MarkReady(ctx context.Context, _ Repo, pr *PR) error {
	if pr == nil || pr.NodeID == "" {
		return fmt.Errorf("no pull request to mark ready")
	}
	var out struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	in := map[string]any{
		"query":     `mutation($id: ID!) { markPullRequestReadyForReview(input: {pullRequestId: $id}) { pullRequest { isDraft } } }`,
		"variables": map[string]any{"id": pr.NodeID},
	}
	if err := a.T.Do(ctx, "POST", "graphql", in, &out); err != nil {
		return err
	}
	if len(out.Errors) > 0 {
		return &Error{Status: 422, Message: out.Errors[0].Message}
	}
	return nil
}

func (a API) RequestReviewers(ctx context.Context, repo Repo, number int, reviewers []string) error {
	users, teams := []string{}, []string{}
	for _, r := range reviewers {
		r = strings.TrimPrefix(r, "@")
		if _, team, ok := strings.Cut(r, "/"); ok {
			teams = append(teams, team)
		} else if r != "" {
			users = append(users, r)
		}
	}
	if len(users)+len(teams) == 0 {
		return nil
	}
	in := map[string]any{"reviewers": users, "team_reviewers": teams}
	return a.T.Do(ctx, "POST", repoPath(repo, fmt.Sprintf("pulls/%d/requested_reviewers", number)), in, nil)
}

func (a API) Checks(ctx context.Context, repo Repo, ref string) ([]Check, error) {
	var runs struct {
		CheckRuns []struct {
			ID          int64      `json:"id"`
			Name        string     `json:"name"`
			Status      string     `json:"status"`
			Conclusion  string     `json:"conclusion"`
			HTMLURL     string     `json:"html_url"`
			StartedAt   *time.Time `json:"started_at"`
			CompletedAt *time.Time `json:"completed_at"`
			App         struct {
				Slug string `json:"slug"`
			} `json:"app"`
			CheckSuite struct {
				ID int64 `json:"id"`
			} `json:"check_suite"`
		} `json:"check_runs"`
	}
	ref = url.PathEscape(ref)
	if err := a.T.Do(ctx, "GET", repoPath(repo, "commits/"+ref+"/check-runs?per_page=100"), nil, &runs); err != nil {
		return nil, err
	}
	var out []Check
	for _, r := range runs.CheckRuns {
		c := Check{ID: r.ID, Name: r.Name, Status: r.Status, Conclusion: r.Conclusion, URL: r.HTMLURL, Actions: r.App.Slug == "github-actions",
			Suite: r.CheckSuite.ID}
		if r.StartedAt != nil {
			c.Started = *r.StartedAt
		}
		if r.CompletedAt != nil {
			c.Completed = *r.CompletedAt
		}
		out = append(out, c)
	}
	out = a.latestRuns(ctx, repo, ref, out, func(i int) string { return runs.CheckRuns[i].App.Slug })
	var status struct {
		Statuses []struct {
			Context   string    `json:"context"`
			State     string    `json:"state"`
			TargetURL string    `json:"target_url"`
			CreatedAt time.Time `json:"created_at"`
			UpdatedAt time.Time `json:"updated_at"`
		} `json:"statuses"`
	}
	if err := a.T.Do(ctx, "GET", repoPath(repo, "commits/"+ref+"/status"), nil, &status); err != nil && !NotFound(err) {
		return nil, err
	}
	seen := map[string]bool{}
	for _, s := range status.Statuses { // newest first: a context's latest state wins
		if seen[s.Context] {
			continue
		}
		seen[s.Context] = true
		c := Check{Name: s.Context, URL: s.TargetURL, Started: s.CreatedAt, Status: "completed"}
		switch s.State {
		case "pending":
			c.Status = "in_progress"
		case "success":
			c.Conclusion, c.Completed = "success", s.UpdatedAt
		default:
			c.Conclusion, c.Completed = "failure", s.UpdatedAt
		}
		out = append(out, c)
	}
	return out, nil
}

// latestRuns keeps each check's newest run, as GitHub's own page does: a workflow run again on the same commit (a PR's
// description edited, say) adds runs beside the old ones. Runs of one app with one name are one check, the newest
// standing, except that Actions jobs of different workflows sharing a name are kept apart when their workflows are
// known. A workflow's runs are looked up only when names repeat; a run whose workflow isn't known (the lookup refused,
// or its suite not listed) is the same check as its name's other runs, so a job that failed then passed shows once.
func (a API) latestRuns(ctx context.Context, repo Repo, ref string, cs []Check, app func(int) string) []Check {
	names := map[string]int{}
	again := false
	for i, c := range cs {
		k := app(i) + "/" + c.Name
		names[k]++
		again = again || names[k] > 1
	}
	if !again {
		return cs
	}
	var flows map[int64]int64 // check suite → workflow
	if slices.ContainsFunc(cs, func(c Check) bool { return c.Actions && names["github-actions/"+c.Name] > 1 }) {
		flows = a.workflows(ctx, repo, ref)
	}
	// A check is a name and a known workflow (0 for a check that isn't Actions'), its newest run standing; runs of no
	// known workflow are their name's alone.
	type check struct {
		name  string
		w     int64
		known bool
	}
	newest := map[check]int{}
	var order []check // as each first appears
	for i, c := range cs {
		k := check{name: app(i) + "/" + c.Name, known: true}
		if c.Actions {
			k.w, k.known = flows[c.Suite]
			if !k.known {
				k.w = 0
			}
		}
		if j, ok := newest[k]; !ok {
			newest[k] = i
			order = append(order, k)
		} else if c.ID > cs[j].ID {
			newest[k] = i
		}
	}
	// A name's newest run of no known workflow is its check's run when it's newer than every known run of the name,
	// which it replaced, and stands where the name first did; older, the known runs replaced it.
	replaced := map[string]bool{} // names whose known runs a newer unknown one replaced
	stale := map[check]bool{}     // unknown runs older than a known one
	for _, k := range order {
		if k.known {
			continue
		}
		u := cs[newest[k]]
		older := false
		for _, o := range order {
			if o.name == k.name && o.known && cs[newest[o]].ID > u.ID {
				older = true
			}
		}
		if older {
			stale[k] = true
		} else {
			replaced[k.name] = true
		}
	}
	var out []Check
	done := map[string]bool{}
	for _, k := range order {
		switch {
		case replaced[k.name]:
			if !done[k.name] {
				out = append(out, cs[newest[check{name: k.name}]])
				done[k.name] = true
			}
		case !stale[k]:
			out = append(out, cs[newest[k]])
		}
	}
	return out
}

// workflows maps the Actions workflow runs on ref, a commit or a branch, from their check suites to their workflows;
// nil when they can't be read.
func (a API) workflows(ctx context.Context, repo Repo, ref string) map[int64]int64 {
	var runs struct {
		WorkflowRuns []struct {
			WorkflowID   int64 `json:"workflow_id"`
			CheckSuiteID int64 `json:"check_suite_id"`
		} `json:"workflow_runs"`
	}
	q := url.Values{"per_page": {"100"}}
	if isSHA(ref) {
		q.Set("head_sha", ref)
	} else {
		q.Set("branch", ref)
	}
	if err := a.T.Do(ctx, "GET", repoPath(repo, "actions/runs?"+q.Encode()), nil, &runs); err != nil {
		return nil
	}
	out := map[int64]int64{}
	for _, r := range runs.WorkflowRuns {
		out[r.CheckSuiteID] = r.WorkflowID
	}
	return out
}

func isSHA(ref string) bool {
	return len(ref) == 40 && strings.Trim(ref, "0123456789abcdef") == ""
}

func (a API) Log(ctx context.Context, repo Repo, c Check) (string, error) {
	if !c.Actions || c.ID == 0 {
		return "", fmt.Errorf("%s isn't an Actions job: its log is at %s", c.Name, c.URL)
	}
	var log string
	err := a.T.Do(ctx, "GET", repoPath(repo, fmt.Sprintf("actions/jobs/%d/logs", c.ID)), nil, &log)
	return log, err
}
