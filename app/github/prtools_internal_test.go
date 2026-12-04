package github

import (
	"strings"
	"testing"
)

func TestGHPRViewDefaultsToTheBranchPR(t *testing.T) {
	log := fakeGHAPI(t, map[string]string{"view": `{"number":7,"title":"feat: x","body":"old"}`})

	out, isErr := callGH(t, "gh_pr_view", map[string]string{})
	if isErr || !strings.Contains(out, `"body":"old"`) {
		t.Fatalf("got %q (error %v)", out, isErr)
	}
	if got := argv(t, log); !strings.HasPrefix(got, "pr\nview\n--json\n") {
		t.Errorf("not the branch's PR, argv:\n%s", got)
	}
}

func TestGHPREditSendsTheBodyAsAFile(t *testing.T) {
	log := fakeGHAPI(t, map[string]string{"edit": "https://github.com/o/r/pull/7"})

	out, isErr := callGH(t, "gh_pr_edit", map[string]string{"pr": "7", "title": "feat: y", "body": "--not a flag"})
	if isErr || out != "Updated https://github.com/o/r/pull/7" {
		t.Fatalf("got %q (error %v)", out, isErr)
	}
	got := argv(t, log)
	for _, want := range []string{"pr\nedit\n7\n", "--title\nfeat: y\n", "--body-file\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("argv lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "--not a flag") {
		t.Errorf("body passed on the command line, argv:\n%s", got)
	}
}

func TestGHPREditRefuses(t *testing.T) {
	log := fakeGHAPI(t, map[string]string{"edit": "ok"})

	if out, isErr := callGH(t, "gh_pr_edit", map[string]string{"pr": "7"}); !isErr {
		t.Errorf("edit with nothing to change accepted: %s", out)
	}
	if out, isErr := callGH(t, "gh_pr_edit", map[string]string{"pr": "--repo=evil/x", "title": "t"}); !isErr {
		t.Errorf("flag as pr accepted: %s", out)
	}
	if got := argv(t, log); got != "" {
		t.Errorf("ran gh for a refused edit, argv:\n%s", got)
	}
}

func TestGHPRJobsListsTheHeadCommitsJobs(t *testing.T) {
	log := fakeGHAPI(t, map[string]string{
		"view": "abc123",
		"repos/{owner}/{repo}/commits/abc123/check-runs": `{"sha":"abc123","jobs":[{"id":9,"name":"test","status":"in_progress","conclusion":null}]}`,
	})

	out, isErr := callGH(t, "gh_pr_jobs", map[string]string{})
	if isErr || !strings.Contains(out, `"status":"in_progress"`) {
		t.Fatalf("got %q (error %v)", out, isErr)
	}
	if got := argv(t, log); !strings.Contains(got, "headRefOid") {
		t.Errorf("head commit not read from the PR, argv:\n%s", got)
	}
}

func TestGHJobLogOfAFinishedJob(t *testing.T) {
	var lines []string
	for i := range 400 {
		lines = append(lines, "line"+string(rune('a'+i%26)))
	}
	fakeGHAPI(t, map[string]string{
		"repos/o/r/actions/jobs/9":      `{"name":"test","status":"completed","conclusion":"failure","steps":[]}`,
		"repos/o/r/actions/jobs/9/logs": strings.Join(lines, "\n") + "\nFAIL: TestX",
	})

	out, isErr := callGH(t, "gh_job_log", map[string]any{"job": 9, "tail": 5, "repo": "o/r"})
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
	log := fakeGHAPI(t, map[string]string{
		"repos/o/r/actions/jobs/9": `{"name":"test","status":"in_progress","conclusion":null,"steps":[` +
			`{"name":"build","status":"completed","conclusion":"success"},{"name":"go test","status":"in_progress","conclusion":null}]}`,
	})

	out, isErr := callGH(t, "gh_job_log", map[string]any{"job": 9, "repo": "o/r"})
	if isErr {
		t.Fatalf("got error %s", out)
	}
	for _, want := range []string{"test is in_progress", "- build: success", "- go test: in_progress"} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q:\n%s", want, out)
		}
	}
	if got := argv(t, log); strings.Contains(got, "/logs") {
		t.Errorf("asked for the log of a running job, argv:\n%s", got)
	}
}

func TestGHJobRerunPostsToTheJob(t *testing.T) {
	log := fakeGHAPI(t, map[string]string{"repos/o/r/actions/jobs/9/rerun": ""})

	out, isErr := callGH(t, "gh_job_rerun", map[string]any{"job": 9, "repo": "o/r"})
	if isErr || out != "Rerunning job 9." {
		t.Fatalf("got %q (error %v)", out, isErr)
	}
	if got := argv(t, log); !strings.Contains(got, "repos/o/r/actions/jobs/9/rerun\n--method\nPOST\n") {
		t.Errorf("not a POST to the job's rerun, argv:\n%s", got)
	}
}

func TestGHJobRerunRefuses(t *testing.T) {
	log := fakeGHAPI(t, map[string]string{})

	if out, isErr := callGH(t, "gh_job_rerun", map[string]any{}); !isErr {
		t.Errorf("rerun with no job accepted: %s", out)
	}
	if out, isErr := callGH(t, "gh_job_rerun", map[string]any{"job": 9, "repo": "../x"}); !isErr {
		t.Errorf("bad repo accepted: %s", out)
	}
	if got := argv(t, log); got != "" {
		t.Errorf("ran gh for a refused rerun, argv:\n%s", got)
	}
	if out, isErr := callGH(t, "gh_job_rerun", map[string]any{"job": 10, "repo": "o/r"}); !isErr {
		t.Errorf("a failed rerun reported success: %s", out)
	}
}
