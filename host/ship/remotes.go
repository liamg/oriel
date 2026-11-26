package ship

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/host/hostapi"
	"github.com/liamg/oriel/host/hostcore"
)

// remotes keeps each checkout's origin URL as its repo's config had it: a sync, a read and a PR lookup each want
// it, for every project, and it changes only when the config does.
type remotes struct {
	mu   sync.Mutex
	urls map[string]remoteURL
}

type remoteURL struct {
	url    string
	config time.Time // the config file's time when it was read
}

// remoteURL is repo's origin URL, read with git only when its config changed since it was last read, or when fresh
// (Read again, a fetch): a config's time can stay put through a change in the same tick. Only an origin found is
// kept: a read that fails, or finds none, has the next ask git again.
func (x *Ships) remoteURL(ctx context.Context, repo gitx.Repo, fresh bool) string {
	_, common := gitx.Dirs(repo.Dir)
	var at time.Time
	if fi, err := os.Stat(filepath.Join(common, "config")); err == nil {
		at = fi.ModTime()
	}
	r := &x.remotes
	r.mu.Lock()
	got, ok := r.urls[repo.Dir]
	r.mu.Unlock()
	if ok && !fresh && !at.IsZero() && got.config.Equal(at) {
		return got.url
	}
	url, err := repo.Origin(ctx)
	if err != nil {
		return got.url // as last read: a git that failed says nothing of the remote
	}
	if url == "" {
		return "" // not kept: one read that finds none (a worktree caught as it's made) mustn't stick
	}
	r.mu.Lock()
	if r.urls == nil {
		r.urls = map[string]remoteURL{}
	}
	r.urls[repo.Dir] = remoteURL{url: url, config: at}
	r.mu.Unlock()
	return url
}

// ProjectRemote is origin's URL in a session's project.
func (x *Ships) ProjectRemote(ctx context.Context, r hostapi.ShipRef) (_ string, err error) {
	defer x.env.Recover("ProjectRemote", &err)
	_, _, repo, err := hostcore.ProjectRepo(ctx, x.env.Git, x.st, x.deps.Kinds, r.Session, r.Project)
	if err != nil {
		return "", err
	}
	return x.remoteURL(ctx, repo, false), nil
}

// ProjectPushURL is the URL a session's project's branch is pushed to when that isn't origin, as a fork's is.
func (x *Ships) ProjectPushURL(ctx context.Context, r hostapi.ShipRef) (_ string, err error) {
	defer x.env.Recover("ProjectPushURL", &err)
	_, p, repo, err := hostcore.ProjectRepo(ctx, x.env.Git, x.st, x.deps.Kinds, r.Session, r.Project)
	if err != nil {
		return "", err
	}
	return repo.PushURL(ctx, p.Branch), nil
}
