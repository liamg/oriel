package catalog

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	gh "github.com/liamg/oriel/integ/github"
)

// fakeREST answers GitHub's REST API from routes ("METHOD path" to JSON), recording each call and what it sent;
// refuse answers a call with its status first, a number of times.
type fakeREST struct {
	routes map[string]string
	refuse map[string][]int
	calls  []string
}

func (f *fakeREST) Do(_ context.Context, method, path string, in, out any) error {
	key := method + " " + path
	call := key
	if in != nil {
		b, _ := json.Marshal(in)
		call += " " + string(b)
	}
	f.calls = append(f.calls, call)
	if st := f.refuse[key]; len(st) > 0 {
		f.refuse[key] = st[1:]
		return &gh.Error{Status: st[0]}
	}
	body, ok := f.routes[key]
	if !ok {
		return &gh.Error{Status: 404}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal([]byte(body), out)
}

func content(s string) string {
	b, _ := json.Marshal(map[string]string{"content": base64.StdEncoding.EncodeToString([]byte(s)), "sha": "blob1"})
	return string(b)
}

func TestGitHubRegistrarReadsAListing(t *testing.T) {
	f := &fakeREST{routes: map[string]string{"GET repos/oriel/registry/contents/plugins/you/x/plugin.toml": content("id = \"you/x\"\n")}}
	g := GitHubRegistrar{T: f}
	b, ok, err := g.Listing(context.Background(), "oriel/registry", "you/x")
	if err != nil || !ok || string(b) != "id = \"you/x\"\n" {
		t.Fatalf("listing %q %v %v", b, ok, err)
	}
	if _, ok, err := g.Listing(context.Background(), "oriel/registry", "you/none"); ok || err != nil {
		t.Errorf("a missing listing: %v %v", ok, err)
	}
}

// OpenPR forks the registry, waits for GitHub to make the fork, puts the file on a branch of it cut from the
// registry's default branch, opens the PR from it, and writes the file again once it names the PR.
func TestGitHubRegistrarOpensThePRFromAFork(t *testing.T) {
	f := &fakeREST{
		routes: map[string]string{
			"GET user":                 `{"login":"you"}`,
			"GET repos/oriel/registry": `{"default_branch":"main"}`,
			"GET repos/oriel/registry/git/ref/heads/main":                             `{"object":{"sha":"base1"}}`,
			"POST repos/oriel/registry/forks":                                         `{}`,
			"POST repos/you/registry/git/refs":                                        `{}`,
			"PUT repos/you/registry/contents/plugins/you/x/plugin.toml":               `{}`,
			"GET repos/you/registry/contents/plugins/you/x/plugin.toml?ref=publish-x": content("first"),
			"POST repos/oriel/registry/pulls":                                         `{"html_url":"https://github.com/oriel/registry/pull/3"}`,
		},
		refuse: map[string][]int{"POST repos/you/registry/git/refs": {404}},
	}
	var waited []time.Duration
	g := GitHubRegistrar{T: f, Wait: func(d time.Duration) { waited = append(waited, d) }}
	url, err := g.OpenPR(context.Background(), "oriel/registry", "publish-x", "plugins/you/x/plugin.toml", "Add you/x", "body",
		func(pr string) []byte { return []byte("first" + pr) })
	if err != nil || url != "https://github.com/oriel/registry/pull/3" {
		t.Fatalf("OpenPR %q %v", url, err)
	}
	got := strings.Join(f.calls, "\n")
	for _, want := range []string{
		`POST repos/you/registry/git/refs {"ref":"refs/heads/publish-x","sha":"base1"}`,
		`"head":"you:publish-x"`,
		`"content":"` + base64.StdEncoding.EncodeToString([]byte("first")) + `"`,
		`"content":"` + base64.StdEncoding.EncodeToString([]byte("firsthttps://github.com/oriel/registry/pull/3")) + `"`,
		`"sha":"blob1"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in:\n%s", want, got)
		}
	}
	if len(waited) != 1 {
		t.Errorf("waited %v for the fork, want once", waited)
	}
}
