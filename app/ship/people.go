package ship

import (
	"context"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/ui/widget"
)

// peopleTTL is how long an org's people answer before its code host is asked again.
const peopleTTL = time.Hour

// peopleCache is who each org's pull requests can ask to review, as its code host last listed them, by orgKey.
type peopleCache struct {
	mu   sync.Mutex
	orgs map[string]*peopleRead
}

type peopleRead struct {
	at      time.Time
	people  []registry.Person
	loading bool
}

// orgKey is the org or group that owns a project's repo, on its code host's site: "github/github.com/acme".
func orgKey(s shipRead) string {
	return s.CodeHost.Name + "/" + s.Site.Host + "/" + path.Dir(s.Repo)
}

// peopleFor are who a project's PR can ask to review, as the reviewer field offers them, less those already on it:
// its org's people as last read, which are read again off the loop when there are none yet or they're older than
// peopleTTL. None when its code host can't list them.
func (x *Ship) peopleFor(id core.SessionID, s shipRead, asked []string) []widget.Suggestion {
	if s.CodeHost == nil || s.CodeHost.People == nil || s.Repo == "" || s.Unkeyed {
		return nil
	}
	k := orgKey(s)
	x.people.mu.Lock()
	if x.people.orgs == nil {
		x.people.orgs = map[string]*peopleRead{}
	}
	r := x.people.orgs[k]
	if r == nil {
		r = &peopleRead{}
		x.people.orgs[k] = r
	}
	if !r.loading && (r.at.IsZero() || x.now().Sub(r.at) > peopleTTL) {
		r.loading = true
		x.readPeople(r, *s.CodeHost, s.codeRepo(id))
	}
	ps := r.people
	x.people.mu.Unlock()
	out := make([]widget.Suggestion, 0, len(ps))
	for _, p := range ps {
		if slices.Contains(asked, strings.TrimPrefix(p.Login, "@")) {
			continue
		}
		detail := p.Name
		if p.Team {
			detail = "team"
		}
		out = append(out, widget.Suggestion{Value: p.Login, Detail: detail})
	}
	return out
}

// readPeople asks the code host for an org's people off the loop; a failed read keeps what was read before, and
// is tried again after peopleTTL.
func (x *Ship) readPeople(r *peopleRead, h registry.CodeHost, repo registry.CodeRepo) {
	x.busy.Go(func() {
		ctx, cancel := context.WithTimeout(x.ctx, time.Minute)
		defer cancel()
		var ps []registry.Person
		err := registry.RecoverAsError(func() (err error) { ps, err = h.People(ctx, repo); return err })
		if err != nil {
			x.h.Log().Debug("ship", "people", repo.Repo, "err", err)
		}
		x.people.mu.Lock()
		r.loading, r.at = false, x.now()
		if err == nil || len(r.people) == 0 {
			r.people = ps
		}
		x.people.mu.Unlock()
		x.h.Redraw()
	})
}
