package catalog

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	gh "github.com/liamg/oriel/integ/github"
)

// GitHubRegistrar is the Registrar through GitHub's REST API with the user's token: it forks the registry, writes the file on
// a branch of the fork, and opens the PR, as Homebrew's bump-formula-pr does.
type GitHubRegistrar struct {
	T gh.Transport
	// Wait is how long to wait for a fork GitHub is still making; time.Sleep if nil.
	Wait func(time.Duration)
}

func (g GitHubRegistrar) Listing(ctx context.Context, registry, id string) ([]byte, bool, error) {
	b, _, err := g.file(ctx, registry, PluginsDir+"/"+id+"/"+PluginFile, "")
	if gh.NotFound(err) {
		return nil, false, nil
	}
	return b, err == nil, err
}

// file is a file of repo at ref (its default branch if ""), and its blob's sha.
func (g GitHubRegistrar) file(ctx context.Context, repo, path, ref string) ([]byte, string, error) {
	var f struct {
		Content string `json:"content"`
		SHA     string `json:"sha"`
	}
	p := "repos/" + repo + "/contents/" + path
	if ref != "" {
		p += "?ref=" + url.QueryEscape(ref)
	}
	if err := g.T.Do(ctx, "GET", p, nil, &f); err != nil {
		return nil, "", err
	}
	b, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(f.Content, "\n", ""))
	return b, f.SHA, err
}

func (g GitHubRegistrar) OpenPR(ctx context.Context, registry, branch, path, title, body string, file func(pr string) []byte) (string, error) {
	var me struct {
		Login string `json:"login"`
	}
	if err := g.T.Do(ctx, "GET", "user", nil, &me); err != nil {
		return "", err
	}
	var up struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := g.T.Do(ctx, "GET", "repos/"+registry, nil, &up); err != nil {
		return "", err
	}
	var head struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	if err := g.T.Do(ctx, "GET", "repos/"+registry+"/git/ref/heads/"+up.DefaultBranch, nil, &head); err != nil {
		return "", err
	}
	if err := g.T.Do(ctx, "POST", "repos/"+registry+"/forks", map[string]any{"default_branch_only": true}, nil); err != nil {
		return "", err
	}
	_, name, _ := strings.Cut(registry, "/")
	fork := me.Login + "/" + name
	if err := g.branch(ctx, fork, branch, head.Object.SHA); err != nil {
		return "", err
	}
	write := func(b []byte, msg string) error {
		_, sha, err := g.file(ctx, fork, path, branch)
		if err != nil && !gh.NotFound(err) {
			return err
		}
		in := map[string]any{"message": msg, "content": base64.StdEncoding.EncodeToString(b), "branch": branch}
		if sha != "" {
			in["sha"] = sha
		}
		return g.T.Do(ctx, "PUT", "repos/"+fork+"/contents/"+path, in, nil)
	}
	first := file("")
	if err := write(first, title); err != nil {
		return "", err
	}
	var pr struct {
		URL string `json:"html_url"`
	}
	in := map[string]any{"title": title, "body": body, "head": me.Login + ":" + branch, "base": up.DefaultBranch}
	if err := g.T.Do(ctx, "POST", "repos/"+registry+"/pulls", in, &pr); err != nil {
		return "", err
	}
	if final := file(pr.URL); string(final) != string(first) {
		if err := write(final, "Record the review PR"); err != nil {
			return pr.URL, err
		}
	}
	return pr.URL, nil
}

// branch points branch of fork at sha, making it or moving it there. GitHub makes a fork in the background: until
// it has, the fork isn't found, and it's asked again.
func (g GitHubRegistrar) branch(ctx context.Context, fork, branch, sha string) error {
	wait := g.Wait
	if wait == nil {
		wait = time.Sleep
	}
	for try := 0; ; try++ {
		err := g.T.Do(ctx, "POST", "repos/"+fork+"/git/refs", map[string]string{"ref": "refs/heads/" + branch, "sha": sha}, nil)
		var e *gh.Error
		if errors.As(err, &e) && e.Status == 422 {
			err = g.T.Do(ctx, "PATCH", "repos/"+fork+"/git/refs/heads/"+branch, map[string]any{"sha": sha, "force": true}, nil)
		}
		if err == nil || !gh.NotFound(err) {
			return err
		}
		if try == 10 {
			return fmt.Errorf("the fork %s isn't there yet: %w", fork, err)
		}
		wait(3 * time.Second) //oriel:realtime GitHub makes a fork in its own time, and says nothing when it's done
	}
}
