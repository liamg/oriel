package github

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"sync"
	"testing"

	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/registry"
)

// fakeREST answers GitHub's REST API from routes, "METHOD path" (path with its query) to a JSON answer; any other
// call is a 404. It records each call and what it sent.
type fakeREST struct {
	mu     sync.Mutex
	routes map[string]string
	calls  []string
}

func (f *fakeREST) Do(_ context.Context, method, path string, in, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	call := method + " " + path
	if in != nil {
		b, _ := json.Marshal(in)
		call += " " + string(b)
	}
	f.calls = append(f.calls, call)
	body, ok := f.routes[method+" "+path]
	if !ok {
		return &gh.Error{Status: 404, Message: "Not Found"}
	}
	if s, ok := out.(*string); ok {
		*s = body
		return nil
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal([]byte(body), out)
}

func (f *fakeREST) sent() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.calls, "\n")
}

// ghProject is a checkout on branch feat whose origin is github.com/o/r, and GitHub's API as routes answer it.
func ghProject(t *testing.T, routes map[string]string) (*Host, *fakeREST, string) {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "feat"}, {"remote", "add", "origin", "https://github.com/o/r.git"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	f := &fakeREST{routes: routes}
	x := &Host{}
	x.clients = gh.Clients{Client: func(string, []string) gh.Client { return gh.API{T: f} }}
	return x, f, dir
}

func callGH(t *testing.T, x *Host, dir, tool string, args any) (string, bool) {
	t.Helper()
	raw, _ := json.Marshal(args)
	for _, g := range x.gatewayTools() {
		if g.Name == tool {
			out, err := g.Run(context.Background(), registry.GatewayCall{Project: "r", Dir: dir, Args: raw})
			if err != nil {
				return err.Error(), true
			}
			return out, false
		}
	}
	t.Fatalf("no gateway tool %s", tool)
	return "", false
}

// The pull request the project's branch has: GET pulls?head=o:feat, then pull 7.
var branchPR = map[string]string{
	"GET repos/o/r/pulls?head=o%3Afeat&per_page=20&state=all": `[{"number":7,"state":"open","head":{"ref":"feat"}}]`,
	"GET repos/o/r/pulls/7": `{"number":7,"title":"feat: x","body":"old","state":"open","html_url":"https://github.com/o/r/pull/7",` +
		`"head":{"ref":"feat","sha":"abc123"},"base":{"ref":"main"}}`,
}

func with(m map[string]string, more map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		out[k] = v
	}
	for k, v := range more {
		out[k] = v
	}
	return out
}

func TestGHRepoVariable(t *testing.T) {
	x, _, dir := ghProject(t, map[string]string{"GET repos/o/r/actions/variables/VERSION": `{"name":"VERSION","value":"1.2"}`})
	out, isErr := callGH(t, x, dir, "gh_repo_variable", map[string]string{"name": "VERSION"})
	if isErr || out != `{"found":true,"name":"VERSION","value":"1.2"}` {
		t.Errorf("got %q (error %v)", out, isErr)
	}
	out, isErr = callGH(t, x, dir, "gh_repo_variable", map[string]string{"name": "MISSING"})
	if isErr || out != `{"found":false}` {
		t.Errorf("missing variable: got %q (error %v), want found false", out, isErr)
	}
}

// With no repo given, a tool asks about the project's origin; a repo given must be owner/name.
func TestGHRepoDefaultsToOrigin(t *testing.T) {
	x, f, dir := ghProject(t, map[string]string{"GET repos/o/r/compare/main...v2": `{"total_commits":3,"commits":[{"sha":"a1","commit":{"message":"feat: a\n\nmore"}}]}`})
	out, isErr := callGH(t, x, dir, "gh_compare", map[string]string{"base": "main", "head": "v2"})
	if isErr || out != `{"commits":[{"sha":"a1","subject":"feat: a"}],"totalCommits":3,"truncated":true}` {
		t.Fatalf("compare: %q (error %v)", out, isErr)
	}
	if out, isErr := callGH(t, x, dir, "gh_compare", map[string]string{"base": "a", "head": "b", "repo": "../etc"}); !isErr {
		t.Errorf("bad repo accepted: %s", out)
	}
	if got := f.sent(); strings.Contains(got, "etc") {
		t.Errorf("asked GitHub about a bad repo:\n%s", got)
	}
}

func TestGHWorkflowRunsQuery(t *testing.T) {
	x, _, dir := ghProject(t, map[string]string{
		"GET repos/a/b/actions/workflows/release.yml/runs?branch=main&per_page=10&status=completed": `{"workflow_runs":[{"id":5,"head_branch":"main","status":"completed","conclusion":"success"}]}`,
	})
	out, isErr := callGH(t, x, dir, "gh_workflow_runs", map[string]any{"workflow": "release.yml", "status": "completed", "branch": "main", "repo": "a/b"})
	if isErr || !strings.Contains(out, `"id":5`) || !strings.Contains(out, `"conclusion":"success"`) {
		t.Fatalf("runs: %q (error %v)", out, isErr)
	}
}

// An annotated tag is a tag object, and the ref points at it.
func TestGHCreateTag(t *testing.T) {
	x, f, dir := ghProject(t, map[string]string{
		"POST repos/o/r/git/tags": `{"sha":"tagsha"}`,
		"POST repos/o/r/git/refs": `{"ref":"refs/tags/v1","object":{"sha":"tagsha"}}`,
	})
	out, isErr := callGH(t, x, dir, "gh_create_tag", map[string]string{"tag": "v1", "sha": "abc", "message": "v1"})
	if isErr || out != `{"ref":"refs/tags/v1","sha":"tagsha"}` {
		t.Fatalf("got %q (error %v)", out, isErr)
	}
	got := f.sent()
	if !strings.Contains(got, `"object":"abc"`) || !strings.Contains(got, `{"ref":"refs/tags/v1","sha":"tagsha"}`) {
		t.Errorf("annotated tag must point the ref at the tag object:\n%s", got)
	}
}

func TestGHCreateTagRefusesExisting(t *testing.T) {
	x, f, dir := ghProject(t, map[string]string{"GET repos/o/r/git/ref/tags/v1": `{"ref":"refs/tags/v1","object":{"sha":"abc"}}`})
	out, isErr := callGH(t, x, dir, "gh_create_tag", map[string]string{"tag": "v1", "sha": "abc"})
	if !isErr || !strings.Contains(out, "already exists") {
		t.Errorf("got %q (error %v), want a refusal", out, isErr)
	}
	if got := f.sent(); strings.Contains(got, "POST") {
		t.Errorf("wrote to GitHub for an existing tag:\n%s", got)
	}
}

func TestGHPRViewDefaultsToTheBranchPR(t *testing.T) {
	x, _, dir := ghProject(t, branchPR)
	out, isErr := callGH(t, x, dir, "gh_pr_view", map[string]string{})
	if isErr || !strings.Contains(out, `"body":"old"`) || !strings.Contains(out, `"headRefName":"feat"`) || !strings.Contains(out, `"state":"open"`) {
		t.Fatalf("got %q (error %v)", out, isErr)
	}
	out, isErr = callGH(t, x, dir, "gh_pr_view", map[string]string{"pr": "https://github.com/o/r/pull/7"})
	if isErr || !strings.Contains(out, `"number":7`) {
		t.Fatalf("by URL: %q (error %v)", out, isErr)
	}
}

// A branch pushed to a fork has its PR named by the fork's owner: you:feat.
func TestGHPRViewOfAForksBranch(t *testing.T) {
	x, f, dir := ghProject(t, nil)
	for _, args := range [][]string{{"remote", "add", "fork", "https://github.com/you/r.git"}, {"config", "remote.pushDefault", "fork"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	callGH(t, x, dir, "gh_pr_view", map[string]string{})
	if got := f.sent(); !strings.Contains(got, "head=you%3Afeat") {
		t.Errorf("the fork's branch wasn't asked for as you:feat:\n%s", got)
	}
}

// An edit sends only what changes, as JSON: a body that looks like a flag is just text.
func TestGHPREditSendsOnlyWhatChanges(t *testing.T) {
	x, f, dir := ghProject(t, with(branchPR, map[string]string{"PATCH repos/o/r/pulls/7": `{"html_url":"https://github.com/o/r/pull/7"}`}))
	out, isErr := callGH(t, x, dir, "gh_pr_edit", map[string]string{"pr": "7", "body": "--not a flag"})
	if isErr || out != "Updated https://github.com/o/r/pull/7" {
		t.Fatalf("got %q (error %v)", out, isErr)
	}
	if got := f.sent(); !strings.Contains(got, `PATCH repos/o/r/pulls/7 {"body":"--not a flag"}`) {
		t.Errorf("the edit sent:\n%s", got)
	}
}

func TestGHPREditRefuses(t *testing.T) {
	x, f, dir := ghProject(t, branchPR)
	if out, isErr := callGH(t, x, dir, "gh_pr_edit", map[string]string{"pr": "7"}); !isErr {
		t.Errorf("edit with nothing to change accepted: %s", out)
	}
	if out, isErr := callGH(t, x, dir, "gh_pr_edit", map[string]string{"pr": "7", "repo": "--repo=evil/x", "title": "t"}); !isErr {
		t.Errorf("a bad repo accepted: %s", out)
	}
	if got := f.sent(); strings.Contains(got, "PATCH") {
		t.Errorf("edited for a refused edit:\n%s", got)
	}
}

func TestGHPRJobsListsTheHeadCommitsJobs(t *testing.T) {
	x, _, dir := ghProject(t, with(branchPR, map[string]string{
		"GET repos/o/r/commits/abc123/check-runs?per_page=100": `{"check_runs":[{"id":9,"name":"test","status":"in_progress","conclusion":null}]}`,
	}))
	out, isErr := callGH(t, x, dir, "gh_pr_jobs", map[string]string{})
	if isErr || !strings.Contains(out, `"sha":"abc123"`) || !strings.Contains(out, `"status":"in_progress"`) {
		t.Fatalf("got %q (error %v)", out, isErr)
	}
}

func TestGHJobLogOfAFinishedJob(t *testing.T) {
	var lines []string
	for i := range 400 {
		lines = append(lines, "line"+string(rune('a'+i%26)))
	}
	x, _, dir := ghProject(t, map[string]string{
		"GET repos/o/r/actions/jobs/9":      `{"name":"test","status":"completed","conclusion":"failure","steps":[]}`,
		"GET repos/o/r/actions/jobs/9/logs": strings.Join(lines, "\n") + "\nFAIL: TestX",
	})
	out, isErr := callGH(t, x, dir, "gh_job_log", map[string]any{"job": 9, "tail": 5})
	if isErr {
		t.Fatalf("log failed: %s", out)
	}
	if !strings.HasPrefix(out, "test: failure\n") || !strings.HasSuffix(out, "FAIL: TestX") {
		t.Errorf("got %q", out)
	}
	if n := strings.Count(out, "\n"); n != 5 {
		t.Errorf("got %d lines of log, want the last 5:\n%s", n, out)
	}
}

func TestGHJobLogOfARunningJobSaysWhereItIs(t *testing.T) {
	x, f, dir := ghProject(t, map[string]string{
		"GET repos/o/r/actions/jobs/9": `{"name":"test","status":"in_progress","conclusion":null,"steps":[` +
			`{"name":"build","status":"completed","conclusion":"success"},{"name":"go test","status":"in_progress","conclusion":null}]}`,
	})
	out, isErr := callGH(t, x, dir, "gh_job_log", map[string]any{"job": 9})
	if isErr {
		t.Fatalf("got error %s", out)
	}
	for _, want := range []string{"test is in_progress", "- build: success", "- go test: in_progress"} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q:\n%s", want, out)
		}
	}
	if got := f.sent(); strings.Contains(got, "/logs") {
		t.Errorf("asked for the log of a running job:\n%s", got)
	}
}

// ci lists the branch's PR's checks, and with logs the failed Actions jobs' logs.
func TestCIListsChecksAndFailedLogs(t *testing.T) {
	x, f, dir := ghProject(t, with(branchPR, map[string]string{
		"GET repos/o/r/commits/abc123/check-runs?per_page=100": `{"check_runs":[` +
			`{"id":1,"name":"lint","status":"completed","conclusion":"success","app":{"slug":"github-actions"}},` +
			`{"id":2,"name":"test","status":"completed","conclusion":"failure","html_url":"https://github.com/o/r/actions/runs/5/job/2","app":{"slug":"github-actions"}}]}`,
		"GET repos/o/r/actions/jobs/2/logs": "ok\nFAIL: TestY",
	}))
	out, isErr := callGH(t, x, dir, "ci", map[string]any{})
	if isErr || !strings.Contains(out, "pass\tlint") || !strings.Contains(out, "fail\ttest") || strings.Contains(out, "FAIL: TestY") {
		t.Fatalf("checks: %q (error %v)", out, isErr)
	}
	out, isErr = callGH(t, x, dir, "ci", map[string]any{"logs": true})
	if isErr || !strings.Contains(out, "--- test ---\nok\nFAIL: TestY") {
		t.Fatalf("with logs: %q (error %v)", out, isErr)
	}
	if got := f.sent(); strings.Contains(got, "jobs/1/logs") {
		t.Errorf("read a passing job's log:\n%s", got)
	}
}

func TestGHJobRerunPostsToTheJob(t *testing.T) {
	x, f, dir := ghProject(t, map[string]string{"POST repos/o/r/actions/jobs/9/rerun": ""})
	out, isErr := callGH(t, x, dir, "gh_job_rerun", map[string]any{"job": 9})
	if isErr || out != "Rerunning job 9." {
		t.Fatalf("got %q (error %v)", out, isErr)
	}
	if got := f.sent(); got != "POST repos/o/r/actions/jobs/9/rerun" {
		t.Errorf("not a POST to the job's rerun:\n%s", got)
	}
}

func TestGHJobRerunRefuses(t *testing.T) {
	x, f, dir := ghProject(t, nil)
	if out, isErr := callGH(t, x, dir, "gh_job_rerun", map[string]any{}); !isErr {
		t.Errorf("rerun with no job accepted: %s", out)
	}
	if out, isErr := callGH(t, x, dir, "gh_job_rerun", map[string]any{"job": 9, "repo": "../x"}); !isErr {
		t.Errorf("bad repo accepted: %s", out)
	}
	if got := f.sent(); got != "" {
		t.Errorf("called GitHub for a refused rerun:\n%s", got)
	}
	if out, isErr := callGH(t, x, dir, "gh_job_rerun", map[string]any{"job": 10}); !isErr {
		t.Errorf("a failed rerun reported success: %s", out)
	}
}
