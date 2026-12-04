package github

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	neturl "net/url"
	"regexp"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/gitx"
	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/registry"
)

// The gateway's gh_* tools: GitHub calls the GitHub MCP server lacks, made through GitHub's REST API with the user's
// token, about the project the call names. Each returns a small JSON.

// repoName is owner/name, neither of them a path's . or .. (validRepo).
var repoName = regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)

func validRepo(repo string) bool {
	owner, name, _ := strings.Cut(repo, "/")
	return repoName.MatchString(repo) && strings.Trim(owner, ".") != "" && strings.Trim(name, ".") != ""
}

// ghCall is a gateway call's repository on GitHub, and the project's branch.
type ghCall struct {
	t      gh.Transport
	api    gh.API
	repo   gh.Repo
	branch string
	head   string // branch as GitHub names a PR's head: owner:branch when it's pushed to a fork
}

// ghCall is the repository call is about: repo (owner/name) when given, else the one the project's branch raises its
// PR on, on that remote's GitHub server.
func (x *Host) ghCall(ctx context.Context, call registry.GatewayCall, repo string) (*ghCall, error) {
	if repo != "" && !validRepo(repo) {
		return nil, fmt.Errorf("repo must be owner/name, got %q", repo)
	}
	g := gitx.Repo{Dir: call.Dir, Env: call.Env}
	branch, _ := g.Branch(ctx)
	remote := g.RemoteURL(ctx, g.PRRemote(ctx, branch))
	host, path, _ := registry.ParseRemote(remote)
	token := ""
	if x.h != nil {
		if s, name, ok := kit.Sites(x.h).Remote(remote); ok && s.Name == "github" {
			host, path, token = s.Site.Host, name, x.token(s.Site)
		}
	}
	repo = cmp.Or(repo, strings.TrimSuffix(strings.Trim(path, "/"), ".git"))
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" {
		return nil, fmt.Errorf("%s has no GitHub remote: give repo as owner/name", cmp.Or(call.Project, "the project"))
	}
	api, ok := x.clients.On(ctx, call.Dir, call.Env, host, token).(gh.API)
	if !ok {
		return nil, errors.New("GitHub's API isn't reachable here")
	}
	c := &ghCall{t: api.T, api: api, repo: gh.Repo{Owner: owner, Name: name}, branch: branch, head: branch}
	if fork, ok := gh.ParseRepo(g.PushURL(ctx, branch)); ok && !strings.EqualFold(fork.Owner, owner) {
		c.head = fork.Owner + ":" + branch
	}
	return c, nil
}

// get and send are REST calls on the repository: path is under repos/owner/name/.
func (c *ghCall) get(ctx context.Context, path string, out any) error {
	return c.t.Do(ctx, "GET", "repos/"+c.repo.String()+"/"+path, nil, out)
}

func (c *ghCall) send(ctx context.Context, method, path string, in, out any) error {
	return c.t.Do(ctx, method, "repos/"+c.repo.String()+"/"+path, in, out)
}

func seg(s string) string { return neturl.PathEscape(s) }

// answer is a tool's JSON answer.
func answer(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

// decodeArgs reads a call's arguments into in: none at all are the defaults.
func decodeArgs(args json.RawMessage, in any) error {
	if len(bytes.TrimSpace(args)) == 0 {
		return nil
	}
	if err := json.Unmarshal(args, in); err != nil {
		return fmt.Errorf("the tool's arguments: %w", err)
	}
	return nil
}

func schema(props map[string]any, required ...string) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"type": "object", "properties": props, "required": append([]string{}, required...)})
	return b
}

// gatewayTools are GitHub's tools for a sandboxed agent's gateway.
func (x *Host) gatewayTools() []registry.GatewayTool {
	return append(append(append(x.ghActionsTools(), x.ghRefTools()...), x.ghPRTools()...), x.ciTool())
}

// ghArgs are the arguments every gh_* tool takes beside its own.
type ghArgs struct {
	Repo string `json:"repo"`
}

// ghProps are a gh_* tool's own arguments' schema, with repo and project added.
func ghProps(p map[string]any) map[string]any {
	p["repo"] = map[string]any{"type": "string", "description": "owner/name; defaults to the project's origin remote"}
	p["project"] = map[string]any{"type": "string", "description": "The project, in a workspace with more than one"}
	return p
}

func strProp() map[string]any { return map[string]any{"type": "string"} }

// addTool adds a gh_* tool to a list.
type addTool func(name, desc string, sch json.RawMessage, readOnly bool, run func(context.Context, registry.GatewayCall) (string, error))

// ghTools collects gh_* tools through the add it hands fill.
func ghTools(fill func(add addTool)) []registry.GatewayTool {
	var out []registry.GatewayTool
	fill(func(name, desc string, sch json.RawMessage, readOnly bool, run func(context.Context, registry.GatewayCall) (string, error)) {
		out = append(out, registry.GatewayTool{Name: name, Desc: desc, InputSchema: sch, ReadOnly: readOnly, Run: run, Source: "github"})
	})
	return out
}

// called decodes a call's arguments into in and finds the repository they name.
func (x *Host) called(ctx context.Context, call registry.GatewayCall, in interface{ repoArg() string }) (*ghCall, error) {
	if err := decodeArgs(call.Args, in); err != nil {
		return nil, err
	}
	return x.ghCall(ctx, call, in.repoArg())
}

func (a *ghArgs) repoArg() string { return a.Repo }

// ghActionsTools read GitHub Actions: a repository variable, and a workflow's runs.
func (x *Host) ghActionsTools() []registry.GatewayTool {
	return ghTools(func(add addTool) {
		add("gh_repo_variable", "Read a GitHub Actions repository variable. Returns {found, name, value}.",
			schema(ghProps(map[string]any{"name": strProp()}), "name"), true,
			func(ctx context.Context, call registry.GatewayCall) (string, error) {
				var in struct {
					ghArgs
					Name string `json:"name"`
				}
				c, err := x.called(ctx, call, &in)
				if err != nil {
					return "", err
				}
				var v struct {
					Name  string `json:"name"`
					Value string `json:"value"`
				}
				if err := c.get(ctx, "actions/variables/"+seg(in.Name), &v); gh.NotFound(err) {
					return `{"found":false}`, nil
				} else if err != nil {
					return "", err
				}
				return answer(map[string]any{"found": true, "name": v.Name, "value": v.Value})
			})

		add("gh_workflow_runs", "List a workflow's recent runs, newest first. workflow is a file name (release.yml) or an id. status filters, e.g. completed, in_progress, success.",
			schema(ghProps(map[string]any{
				"workflow": strProp(), "status": strProp(), "branch": strProp(),
				"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
			}), "workflow"), true,
			func(ctx context.Context, call registry.GatewayCall) (string, error) {
				var in struct {
					ghArgs
					Workflow string `json:"workflow"`
					Status   string `json:"status"`
					Branch   string `json:"branch"`
					Limit    int    `json:"limit"`
				}
				c, err := x.called(ctx, call, &in)
				if err != nil {
					return "", err
				}
				if in.Limit <= 0 || in.Limit > 100 {
					in.Limit = 10
				}
				q := neturl.Values{"per_page": {fmt.Sprint(in.Limit)}}
				if in.Status != "" {
					q.Set("status", in.Status)
				}
				if in.Branch != "" {
					q.Set("branch", in.Branch)
				}
				var runs struct {
					Runs []struct {
						ID         int64  `json:"id"`
						HeadBranch string `json:"head_branch"`
						HeadSHA    string `json:"head_sha"`
						Status     string `json:"status"`
						Conclusion string `json:"conclusion"`
						URL        string `json:"html_url"`
						CreatedAt  string `json:"created_at"`
					} `json:"workflow_runs"`
				}
				if err := c.get(ctx, "actions/workflows/"+seg(in.Workflow)+"/runs?"+q.Encode(), &runs); err != nil {
					return "", err
				}
				out := []map[string]any{}
				for _, r := range runs.Runs {
					out = append(out, map[string]any{"id": r.ID, "headBranch": r.HeadBranch, "headSha": r.HeadSHA, "status": r.Status,
						"conclusion": r.Conclusion, "url": r.URL, "createdAt": r.CreatedAt})
				}
				return answer(out)
			})
	})
}

// ghRefTools compare refs, find tags and create one.
func (x *Host) ghRefTools() []registry.GatewayTool {
	return ghTools(func(add addTool) {
		add("gh_compare", "Compare two refs: the commits in head that base lacks. Returns totalCommits and each commit's sha and subject; truncated is set when GitHub cut the list short.",
			schema(ghProps(map[string]any{"base": strProp(), "head": strProp()}), "base", "head"), true,
			func(ctx context.Context, call registry.GatewayCall) (string, error) {
				var in struct {
					ghArgs
					Base string `json:"base"`
					Head string `json:"head"`
				}
				c, err := x.called(ctx, call, &in)
				if err != nil {
					return "", err
				}
				var cmp struct {
					Total   int `json:"total_commits"`
					Commits []struct {
						SHA    string `json:"sha"`
						Commit struct {
							Message string `json:"message"`
						} `json:"commit"`
					} `json:"commits"`
				}
				if err := c.get(ctx, "compare/"+seg(in.Base)+"..."+seg(in.Head), &cmp); err != nil {
					return "", err
				}
				commits := []map[string]string{}
				for _, k := range cmp.Commits {
					subject, _, _ := strings.Cut(k.Commit.Message, "\n")
					commits = append(commits, map[string]string{"sha": k.SHA, "subject": subject})
				}
				out := map[string]any{"totalCommits": cmp.Total, "commits": commits}
				if cmp.Total > len(cmp.Commits) {
					out["truncated"] = true
				}
				return answer(out)
			})

		add("gh_matching_refs", "List the tags whose names start with prefix, e.g. v1.2. Returns each tag's ref and sha.",
			schema(ghProps(map[string]any{"prefix": strProp()}), "prefix"), true,
			func(ctx context.Context, call registry.GatewayCall) (string, error) {
				var in struct {
					ghArgs
					Prefix string `json:"prefix"`
				}
				c, err := x.called(ctx, call, &in)
				if err != nil {
					return "", err
				}
				var refs []gitRef
				if err := c.get(ctx, "git/matching-refs/tags/"+seg(in.Prefix), &refs); err != nil {
					return "", err
				}
				out := []map[string]string{}
				for _, r := range refs {
					out = append(out, r.short())
				}
				return answer(out)
			})

		add("gh_create_tag", "Create a tag on GitHub at a commit. With message it is an annotated tag; without, a lightweight one. Refuses a tag that exists.",
			schema(ghProps(map[string]any{"tag": strProp(), "sha": strProp(), "message": strProp()}), "tag", "sha"), false,
			func(ctx context.Context, call registry.GatewayCall) (string, error) {
				var in struct {
					ghArgs
					Tag     string `json:"tag"`
					SHA     string `json:"sha"`
					Message string `json:"message"`
				}
				c, err := x.called(ctx, call, &in)
				if err != nil {
					return "", err
				}
				if in.Tag == "" || in.SHA == "" {
					return "", errors.New("tag and sha are required")
				}
				if err := c.get(ctx, "git/ref/tags/"+seg(in.Tag), &gitRef{}); err == nil {
					return "", fmt.Errorf("tag %s already exists", in.Tag)
				} else if !gh.NotFound(err) {
					return "", err
				}
				target := in.SHA
				if in.Message != "" {
					var tag struct {
						SHA string `json:"sha"`
					}
					if err := c.send(ctx, "POST", "git/tags", map[string]string{"tag": in.Tag, "message": in.Message, "object": in.SHA, "type": "commit"}, &tag); err != nil {
						return "", err
					}
					target = tag.SHA
				}
				var ref gitRef
				if err := c.send(ctx, "POST", "git/refs", map[string]string{"ref": "refs/tags/" + in.Tag, "sha": target}, &ref); err != nil {
					return "", err
				}
				return answer(ref.short())
			})
	})
}

// gitRef is a ref as GitHub's git API has it.
type gitRef struct {
	Ref    string `json:"ref"`
	Object struct {
		SHA string `json:"sha"`
	} `json:"object"`
}

func (r gitRef) short() map[string]string {
	return map[string]string{"ref": r.Ref, "sha": r.Object.SHA}
}
