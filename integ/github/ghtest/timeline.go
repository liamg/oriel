package ghtest

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	gh "github.com/liamg/oriel/integ/github"
)

// A PR's history on the fake: the commits pushed to it (by whom, when), what happened to it (merged, closed,
// reopened, ready, retitled), and gh.API.PRTimeline's GraphQL over those, its reviews, conversation and each commit's
// checks.

// happening is something that happened to a PR that its state alone doesn't keep.
type happening struct {
	kind, actor, text string
	at                time.Time
}

// PushCommit pushes a commit to a PR by c.Author (the PR's author when ""), stamped with the fake's next minute: its
// head is now c.SHA.
func (s *Server) PushCommit(repo string, number int, c gh.PRCommit) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c.Date = s.tick()
	s.addCommit(repo, number, c)
}

// ReopenPR opens a closed pull request again, as its author would.
func (s *Server) ReopenPR(repo string, number int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, p := s.findNum(repo, number); p != nil {
		p.State = "open"
		s.happened(repo, number, gh.EventReopened, s.prAuthor(repo, p), "")
	}
}

// SetDraft puts a pull request back to draft, as its author would.
func (s *Server) SetDraft(repo string, number int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, p := s.findNum(repo, number); p != nil {
		p.Draft = true
		s.happened(repo, number, gh.EventDraft, s.prAuthor(repo, p), "")
	}
}

// addCommit puts c on a PR's branch. s.mu is held.
func (s *Server) addCommit(repo string, number int, c gh.PRCommit) {
	k := prKey(repo, number)
	s.commits[k] = append(s.commits[k], c.SHA)
	if s.pushed == nil {
		s.pushed = map[string]gh.PRCommit{}
	}
	s.pushed[repo+"@"+c.SHA] = c
	z := s.sizes[k]
	z.HeadSHA = c.SHA
	s.sizes[k] = z
}

// happened records what happened to a PR, at the fake's next minute. s.mu is held.
func (s *Server) happened(repo string, number int, kind, actor, text string) {
	if s.history == nil {
		s.history = map[string][]happening{}
	}
	k := prKey(repo, number)
	s.history[k] = append(s.history[k], happening{kind: kind, actor: actor, text: text, at: s.tick()})
}

// prAuthor is who opened p. s.mu is held.
func (s *Server) prAuthor(repo string, p *gh.PR) string {
	return cmp.Or(s.sizes[prKey(repo, p.Number)].Author, p.Author, s.login)
}

// timeline answers gh.API.PRTimeline's GraphQL, its items in the order they happened.
func (s *Server) timeline(w http.ResponseWriter, vars map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	repo := fmt.Sprint(vars["owner"]) + "/" + fmt.Sprint(vars["name"])
	n, _ := vars["number"].(float64)
	_, p := s.findNum(repo, int(n))
	if p == nil {
		reply(w, 200, map[string]any{"errors": []map[string]string{{"message": "Could not resolve to a PullRequest"}}})
		return
	}
	k := prKey(repo, p.Number)
	type item struct {
		at   time.Time
		node map[string]any
	}
	var items []item
	who := func(l string) map[string]string { return map[string]string{"login": l} }
	for _, sha := range s.commits[k] {
		c, ok := s.pushed[repo+"@"+sha]
		if !ok {
			c = gh.PRCommit{SHA: sha, Date: p.Created}
		}
		author := cmp.Or(c.Author, s.prAuthor(repo, p))
		commit := map[string]any{"oid": sha, "messageHeadline": cmp.Or(c.Message, "commit "+sha[:min(7, len(sha))]), "committedDate": c.Date,
			"author": map[string]any{"name": author, "user": who(author)}, "statusCheckRollup": s.checkRollup(repo, sha)}
		items = append(items, item{c.Date, map[string]any{"__typename": gh.EventCommit, "url": fmt.Sprintf("%s/commits/%s", p.URL, sha), "commit": commit}})
	}
	for _, r := range s.reviews[k] {
		items = append(items, item{r.Submitted, map[string]any{"__typename": gh.EventReview, "author": who(r.User), "state": r.State,
			"submittedAt": r.Submitted, "url": r.URL}})
	}
	for _, c := range s.issue[k] {
		items = append(items, item{c.Created, map[string]any{"__typename": gh.EventComment, "author": who(c.User), "createdAt": c.Created, "url": c.URL}})
	}
	for _, h := range s.history[k] {
		node := map[string]any{"__typename": h.kind, "actor": who(h.actor), "createdAt": h.at}
		switch h.kind {
		case gh.EventRenamed:
			node["currentTitle"] = h.text
		case gh.EventMerged:
			node["mergeRefName"] = h.text
		}
		items = append(items, item{h.at, node})
	}
	slices.SortStableFunc(items, func(a, b item) int { return a.at.Compare(b.at) })
	nodes := []map[string]any{}
	for _, it := range items {
		nodes = append(nodes, it.node)
	}
	reply(w, 200, map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": map[string]any{
		"url": p.URL, "createdAt": p.Created, "author": who(s.prAuthor(repo, p)), "baseRefName": p.Base,
		"timelineItems": map[string]any{"nodes": nodes}}}}})
}

// checkRollup is a commit's statusCheckRollup with each of its checks; nil with none. s.mu is held.
func (s *Server) checkRollup(repo, sha string) any {
	cs := s.checks[repo+"@"+sha]
	r, ok := rollup(cs).(map[string]string)
	if !ok {
		return nil
	}
	var contexts []map[string]any
	for _, c := range cs {
		ctx := map[string]any{"__typename": "CheckRun", "conclusion": strings.ToUpper(c.Conclusion)}
		if !c.Completed.IsZero() {
			ctx["completedAt"] = c.Completed
		}
		contexts = append(contexts, ctx)
	}
	return map[string]any{"state": r["state"], "contexts": map[string]any{"nodes": contexts}}
}
