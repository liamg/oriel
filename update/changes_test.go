package update_test

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/liamg/oriel/update"
)

// An update shows what every version it goes past changed, not only the newest: each published release after the
// running one, up to and including the newest, newest first. A draft, a pre-release on stable, an older release and
// one signed by a key this build doesn't trust are left out.
func TestChangesAreEveryReleaseAnUpdateGoesPast(t *testing.T) {
	key, other := testKey(t), testKey(t)
	notes := func(k ed25519.PrivateKey, version, text string) update.Release {
		t.Helper()
		rel, err := update.Sign(k, update.Manifest{Version: version, Notes: text})
		if err != nil {
			t.Fatal(err)
		}
		return rel
	}
	rels := map[string]update.Release{
		"v0.0.11": notes(key, "v0.0.11", "older"), "v0.0.13": notes(key, "v0.0.13", "thirteen"),
		"v0.0.14": notes(key, "v0.0.14", "No notable changes."), "v0.0.15": notes(key, "v0.0.15", "fifteen"),
		"rc": notes(key, "v0.0.16-rc.1", "pre"), "forged": notes(other, "v0.0.14", "forged"),
	}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assets := func(id string) string {
			return `"assets":[{"name":"manifest.json","url":"` + srv.URL + `/a/` + id + `/m"},{"name":"manifest.sig","url":"` + srv.URL + `/a/` + id + `/s"}]`
		}
		if r.URL.Path == "/repos/liamg/oriel/releases" {
			_, _ = w.Write([]byte(`[{"prerelease":true,` + assets("rc") + `},{"draft":true,` + assets("v0.0.16") + `},{` + assets("v0.0.15") +
				`},{` + assets("forged") + `},{` + assets("v0.0.14") + `},{` + assets("v0.0.13") + `},{` + assets("v0.0.11") + `}]`))
			return
		}
		id, file := filepath.Base(filepath.Dir(r.URL.Path)), filepath.Base(r.URL.Path)
		rel, ok := rels[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if file == "m" {
			_, _ = w.Write(rel.Manifest)
		} else {
			_, _ = w.Write(rel.Signature)
		}
	}))
	defer srv.Close()
	gh := &update.GitHub{Repo: "liamg/oriel", Base: srv.URL}
	trust := []ed25519.PublicKey{key.Public().(ed25519.PublicKey)}
	ctx := context.Background()

	_, newest, err := update.Check(ctx, gh, trust, update.Stable, "v0.0.12")
	if err != nil || newest.Version != "v0.0.15" {
		t.Fatalf("newest = %+v, %v", newest, err)
	}
	var got []string
	for _, m := range update.Changes(ctx, gh, trust, update.Stable, "v0.0.12", newest) {
		got = append(got, m.Version+": "+m.Notes)
	}
	want := []string{"v0.0.15: fifteen", "v0.0.14: No notable changes.", "v0.0.13: thirteen"}
	if len(got) != len(want) {
		t.Fatalf("changes = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("changes = %q, want %q", got, want)
			break
		}
	}

	// A source that can't list its releases gives the newest alone.
	if ch := update.Changes(ctx, update.Dir(t.TempDir()), trust, update.Stable, "v0.0.12", newest); len(ch) != 1 || ch[0].Version != "v0.0.15" {
		t.Errorf("a single release's changes = %+v", ch)
	}
}

// A check from one release behind reads only what it needs: the release list once, the newest's manifest and
// signature once, and those of the releases in between; older releases are passed over by their tag before anything
// of theirs is read. The user's token is looked up once a listing, not for every file.
//
// ref:   github-rest/releases.json
// quote: "The name of the tag."
func TestACheckReadsOnlyTheReleasesItGoesPast(t *testing.T) {
	key := testKey(t)
	var tags []string
	rels := map[string]update.Release{}
	for i := 1; i <= 20; i++ {
		v := fmt.Sprintf("v0.0.%d", i)
		rel, err := update.Sign(key, update.Manifest{Version: v, Notes: "notes " + v})
		if err != nil {
			t.Fatal(err)
		}
		rels[v] = rel
		tags = append([]string{v}, tags...)
	}
	var mu sync.Mutex
	reads := map[string]int{}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		reads[r.URL.Path]++
		mu.Unlock()
		if r.URL.Path == "/repos/liamg/oriel/releases" {
			var list []string
			for _, tag := range tags {
				list = append(list, `{"tag_name":"`+tag+`","assets":[{"name":"manifest.json","url":"`+srv.URL+`/a/`+tag+`/m"},`+
					`{"name":"manifest.sig","url":"`+srv.URL+`/a/`+tag+`/s"}]}`)
			}
			_, _ = w.Write([]byte("[" + strings.Join(list, ",") + "]"))
			return
		}
		rel, ok := rels[filepath.Base(filepath.Dir(r.URL.Path))]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if filepath.Base(r.URL.Path) == "m" {
			_, _ = w.Write(rel.Manifest)
		} else {
			_, _ = w.Write(rel.Signature)
		}
	}))
	defer srv.Close()
	var lookups atomic.Int32
	gh := &update.GitHub{Repo: "liamg/oriel", Base: srv.URL, Token: func(context.Context) (string, error) {
		lookups.Add(1)
		return "", nil
	}}
	u := &update.Updater{Source: gh, Keys: []ed25519.PublicKey{key.Public().(ed25519.PublicKey)}, Version: "v0.0.18"}
	m, err := u.Check(context.Background(), update.Stable)
	if err != nil || m.Version != "v0.0.20" {
		t.Fatalf("check = %+v, %v", m, err)
	}
	var got []string
	for _, c := range u.Changes() {
		got = append(got, c.Version)
	}
	if strings.Join(got, " ") != "v0.0.20 v0.0.19" {
		t.Errorf("changes = %v", got)
	}
	mu.Lock()
	defer mu.Unlock()
	want := map[string]int{"/repos/liamg/oriel/releases": 1, "/a/v0.0.20/m": 1, "/a/v0.0.20/s": 1, "/a/v0.0.19/m": 1, "/a/v0.0.19/s": 1}
	for path, n := range reads {
		if want[path] != n {
			t.Errorf("%s read %d times, want %d", path, n, want[path])
		}
	}
	for path, n := range want {
		if reads[path] != n {
			t.Errorf("%s read %d times, want %d", path, reads[path], n)
		}
	}
	if n := lookups.Load(); n > 2 {
		t.Errorf("the token was looked up %d times for a check, want at most 2", n)
	}
}
