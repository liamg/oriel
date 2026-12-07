//oriel:kind review

package worktree

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/liamg/oriel/host/hostapi"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/gitx"
)

// addPRProject fetches the PR's head from spec.PRRef and pins a worktree there.
func addPRProject(ctx context.Context, root string, m *hostapi.Manifest, r core.Repo, spec core.SessionSpec) (hostapi.ManifestEntry, error) {
	from, ref, err := prRefs(spec.PR, spec.PRRef, root)
	if err != nil {
		return hostapi.ManifestEntry{}, err
	}
	if err := fetchPR(ctx, r.Path, from, ref); err != nil {
		return hostapi.ManifestEntry{}, err
	}
	p, err := addProject(ctx, root, m, r.Path, "", ref, true)
	if err != nil || spec.PRBase == "" {
		return p, err
	}
	base := spec.PRBase
	if err := (gitx.Repo{Dir: r.Path}).FetchRef(ctx, "refs/heads/"+base, "refs/remotes/origin/"+base); err != nil {
		return p, nil // Changed compares with the default branch
	}
	return p, pinBase(ctx, gitx.Repo{Dir: filepath.Join(root, p.Dir)}, "origin/"+base)
}

// pinBase sets a review's base to ref, with Changed pinned at the PR's fork point from it, so a merge or a fetch
// moving ref doesn't empty Changed. A head already in ref (merged) keeps the fork point it had.
func pinBase(ctx context.Context, g gitx.Repo, ref string) error {
	fork, err := g.MergeBaseOf(ctx, "HEAD", ref)
	if err != nil {
		return g.SetBase(ctx, ref)
	}
	if head, _ := g.Head(ctx); fork == head {
		if had, pin := g.BaseSet(ctx); had == ref && pin != "" {
			return nil
		}
	}
	return g.SetBaseAt(ctx, ref, fork)
}

// repin fetches a review's base again and pins it at the moved head's fork point.
func repin(ctx context.Context, repo string, g gitx.Repo) {
	ref, _ := g.BaseSet(ctx)
	branch, ok := strings.CutPrefix(ref, "origin/")
	if !ok {
		return
	}
	_ = gitx.Repo{Dir: repo}.FetchRef(ctx, "refs/heads/"+branch, "refs/remotes/"+ref)
	_ = pinBase(ctx, g, ref)
}

// prRefs are where a review's PR is fetched from, as its code host said, and the ref it's kept at.
func prRefs(url, from, root string) (string, string, error) {
	if from = strings.TrimSpace(from); from == "" {
		return "", "", fmt.Errorf("no code host says where %s is fetched from", url)
	}
	return from, "refs/oriel/pr/" + filepath.Base(root), nil
}

func fetchPR(ctx context.Context, repo, from, ref string) error {
	if err := (gitx.Repo{Dir: repo}).FetchRef(ctx, from, ref); err != nil {
		return fmt.Errorf("fetching %s: %w", from, err)
	}
	return nil
}

// UpdatePR fetches a review's pull request again and moves its pinned worktrees to the head it has now, answering
// the projects that moved.
func (x *Worktrees) UpdatePR(ctx context.Context, r hostapi.UpdatePRReq) (_ map[string]hostapi.PRMove, err error) {
	defer x.env.Recover("UpdatePR", &err)
	id := r.Session
	se, err := x.st.Session(id)
	if err != nil {
		return nil, err
	}
	rd, ok := core.DataOf[core.ReviewData](se)
	if !ok || rd.PR == "" {
		return nil, fmt.Errorf("session %s isn't reviewing a pull request", id)
	}
	from, ref, err := prRefs(rd.PR, rd.PRRef, se.Dir)
	if err != nil {
		return nil, err
	}
	moved := map[string]hostapi.PRMove{}
	projects := slices.Clone(se.Projects)
	for i, p := range projects {
		if !p.Detached || p.Repo == "" || p.Base != ref {
			continue
		}
		if err := fetchPR(ctx, p.Repo, from, ref); err != nil {
			return nil, fmt.Errorf("%s: %w", p.Name, err)
		}
		g := gitx.Repo{Dir: p.Dir}
		head, err := g.Rev(ctx, ref)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p.Name, err)
		}
		if head == p.Commit {
			continue
		}
		n := 1
		if c, err := g.CountCommits(ctx, head, cmp.Or(p.Commit, "HEAD")); err == nil && c > 0 {
			n = c
		}
		if err := g.Detach(ctx, head); err != nil {
			return nil, fmt.Errorf("%s: %w", p.Name, err)
		}
		repin(ctx, p.Repo, g)
		projects[i].Commit, moved[p.Name] = head, hostapi.PRMove{From: p.Commit, To: head, Commits: n}
	}
	if len(moved) == 0 {
		return moved, nil
	}
	if err := x.st.Emit(core.ProjectsChanged{ID: se.ID, Branch: se.Branch, Projects: projects, Past: se.Past, Started: se.Started}); err != nil {
		return nil, err
	}
	x.recordProjects(se.ID)
	return moved, nil
}
