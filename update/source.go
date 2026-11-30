package update

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/internal/atomicfile"
	"github.com/liamg/oriel/semver"
)

// The files of a release besides its artifacts.
const (
	ManifestFile  = "manifest.json"
	SignatureFile = "manifest.sig"
)

// Source is where the app finds releases.
type Source interface {
	// Latest is the newest release on channel.
	Latest(ctx context.Context, channel string) (Release, error)
	// Open reads one file of the release Latest last returned.
	Open(ctx context.Context, name string) (io.ReadCloser, error)
}

// History is a source that can list every published release on a channel, newest first: the update card shows the
// notes of each version an update goes past, not only the newest's. Each is verified before it's read.
type History interface {
	// Releases lists those newer than after, or all of them for "": one whose name (a tag, a directory) is a version
	// no newer than after is passed over unread. A name decides only what's left out; what's kept is verified.
	Releases(ctx context.Context, channel, after string) ([]Release, error)
}

// passedOver says a listing of releases after after can leave out the one named name unread: name is a version no
// newer. A name that isn't a version is read, and its manifest decides.
func passedOver(name, after string) bool {
	if after == "" {
		return false
	}
	if _, err := semver.Parse(name); err != nil {
		return false
	}
	return !Newer(name, after)
}

// Dir is a release laid out in a directory: manifest.json, manifest.sig and the artifacts.
type Dir string

func (d Dir) Latest(context.Context, string) (Release, error) {
	m, err := os.ReadFile(filepath.Join(string(d), ManifestFile))
	if err != nil {
		return Release{}, err
	}
	sig, err := os.ReadFile(filepath.Join(string(d), SignatureFile))
	if err != nil {
		return Release{}, err
	}
	return Release{Manifest: m, Signature: sig}, nil
}

func (d Dir) Open(_ context.Context, name string) (io.ReadCloser, error) {
	if !filepath.IsLocal(name) {
		return nil, fmt.Errorf("bad artifact name %q", name)
	}
	return os.Open(filepath.Join(string(d), name))
}

// Dirs is releases laid out one to a directory under it, each as Dir lays one out, the directory named by the version:
// the newest is Latest.
type Dirs string

func (d Dirs) Releases(ctx context.Context, channel, after string) ([]Release, error) {
	entries, err := os.ReadDir(string(d))
	if err != nil {
		return nil, err
	}
	var out []Release
	for _, e := range entries {
		if !e.IsDir() || passedOver(e.Name(), after) {
			continue
		}
		if rel, err := Dir(filepath.Join(string(d), e.Name())).Latest(ctx, channel); err == nil {
			out = append(out, rel)
		}
	}
	return out, nil
}

func (d Dirs) Latest(ctx context.Context, channel string) (Release, error) {
	dir, err := d.newest()
	if err != nil {
		return Release{}, err
	}
	return Dir(dir).Latest(ctx, channel)
}

func (d Dirs) Open(ctx context.Context, name string) (io.ReadCloser, error) {
	dir, err := d.newest()
	if err != nil {
		return nil, err
	}
	return Dir(dir).Open(ctx, name)
}

// newest is the directory named by the highest version.
func (d Dirs) newest() (string, error) {
	entries, err := os.ReadDir(string(d))
	if err != nil {
		return "", err
	}
	best := ""
	for _, e := range entries {
		if e.IsDir() && (best == "" || Newer(e.Name(), best)) {
			best = e.Name()
		}
	}
	if best == "" {
		return "", fmt.Errorf("no release in %s", string(d))
	}
	return filepath.Join(string(d), best), nil
}

// Write lays rel out in dir, with its artifacts' bytes by name: what CI publishes.
func Write(dir string, rel Release, files map[string][]byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	all := map[string][]byte{ManifestFile: rel.Manifest, SignatureFile: rel.Signature}
	maps.Copy(all, files)
	for name, b := range all {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// GitHub is releases of a GitHub repo: a public one read without a token, a private one with the user's.
type GitHub struct {
	Repo   string // owner/name
	Base   string // https://api.github.com/ if ""
	Token  func(ctx context.Context) (string, error)
	Client *http.Client // http.DefaultClient if nil

	mu     sync.Mutex
	assets map[string]gh.Asset // the last release's, by name
	listed []gh.Release        // the list Latest last read, for the Releases after it to take rather than read again
	latest struct {            // the release Latest last returned, by its tag
		tag string
		rel Release
	}
}

// releaseReads are how many of a listing's manifests are read at once.
const releaseReads = 4

func (g *GitHub) rest() gh.REST { return gh.REST{Base: g.Base, Token: g.Token, Client: g.Client} }

// session is a client for one listing's requests, the user's token looked up once for all of them.
func (g *GitHub) session(ctx context.Context) (gh.REST, error) {
	r := g.rest()
	if g.Token == nil {
		return r, nil
	}
	tok, err := g.Token(ctx)
	if err != nil {
		return r, err
	}
	r.Token = func(context.Context) (string, error) { return tok, nil }
	return r, nil
}

// listed is the repo's releases on channel with a manifest and its signature, newest first.
func listed(list []gh.Release, channel string) []gh.Release {
	var out []gh.Release
	for _, rel := range list {
		_, m := rel.Asset(ManifestFile)
		_, sig := rel.Asset(SignatureFile)
		if !rel.Draft && (!rel.Prerelease || channel == Nightly) && m && sig {
			out = append(out, rel)
		}
	}
	return out
}

// Latest is the newest release with a manifest: a pre-release counts only on the nightly channel.
func (g *GitHub) Latest(ctx context.Context, channel string) (Release, error) {
	r, err := g.session(ctx)
	if err != nil {
		return Release{}, err
	}
	list, err := r.Releases(ctx, g.Repo, 30)
	if err != nil {
		return Release{}, g.private(ctx, err)
	}
	rels := listed(list, channel)
	if len(rels) == 0 {
		return Release{}, fmt.Errorf("%s has no %s release", g.Repo, channel)
	}
	newest := rels[0]
	out, err := g.readRelease(ctx, r, newest)
	if err != nil {
		return Release{}, err
	}
	assets := map[string]gh.Asset{}
	for _, a := range newest.Assets {
		assets[a.Name] = a
	}
	g.mu.Lock()
	g.assets, g.listed = assets, list
	g.latest.tag, g.latest.rel = newest.Tag, out
	g.mu.Unlock()
	return out, nil
}

// Releases is every published release with a manifest newer than after, newest first, as Latest picks among them:
// the list Latest read just before, if there is one, and the release it returned, without reading them again.
func (g *GitHub) Releases(ctx context.Context, channel, after string) ([]Release, error) {
	r, err := g.session(ctx)
	if err != nil {
		return nil, err
	}
	g.mu.Lock()
	list, latestTag, latest := g.listed, g.latest.tag, g.latest.rel
	g.listed = nil
	g.mu.Unlock()
	if list == nil {
		if list, err = r.Releases(ctx, g.Repo, 30); err != nil {
			return nil, g.private(ctx, err)
		}
	}
	var rels []gh.Release
	for _, rel := range listed(list, channel) {
		if !passedOver(rel.Tag, after) {
			rels = append(rels, rel)
		}
	}
	out := make([]Release, len(rels))
	errs := make([]error, len(rels))
	slots := make(chan struct{}, releaseReads)
	var wg sync.WaitGroup
	for i, rel := range rels {
		if rel.Tag != "" && rel.Tag == latestTag {
			out[i] = latest
			continue
		}
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			out[i], errs[i] = g.readRelease(ctx, r, rel)
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return out, nil
}

// readRelease reads rel's manifest and its signature.
func (g *GitHub) readRelease(ctx context.Context, r gh.REST, rel gh.Release) (Release, error) {
	m, _ := rel.Asset(ManifestFile)
	sig, _ := rel.Asset(SignatureFile)
	man, err := g.readAsset(ctx, r, m)
	if err != nil {
		return Release{}, err
	}
	signature, err := g.readAsset(ctx, r, sig)
	if err != nil {
		return Release{}, err
	}
	return Release{Manifest: man, Signature: signature}, nil
}

// readAsset reads a small file of a release, up to 1MB.
func (g *GitHub) readAsset(ctx context.Context, r gh.REST, a gh.Asset) ([]byte, error) {
	b, err := r.ReadAsset(ctx, a, 1<<20)
	if err != nil {
		return nil, g.private(ctx, err)
	}
	return b, nil
}

func (g *GitHub) Open(ctx context.Context, name string) (io.ReadCloser, error) {
	g.mu.Lock()
	a, ok := g.assets[name]
	g.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("the release has no %s", name)
	}
	rc, err := g.rest().OpenAsset(ctx, a)
	return rc, g.private(ctx, err)
}

// private says, of GitHub's 404 read with no token, that a private repo needs one.
func (g *GitHub) private(ctx context.Context, err error) error {
	if !gh.NotFound(err) {
		return err
	}
	if g.Token != nil {
		if tok, _ := g.Token(ctx); tok != "" {
			return err
		}
	}
	return fmt.Errorf("%w: a private repo needs a GitHub token (GH_TOKEN, or gh auth login)", err)
}

// Cache keeps each artifact the app downloads, checked against the manifest.
type Cache struct {
	Dir      string
	Source   Source
	Progress Progress
}

// Open reads a from the cache, downloading it first if it isn't there yet.
func (c Cache) Open(ctx context.Context, m Manifest, a Artifact) (io.ReadCloser, error) {
	if !filepath.IsLocal(a.Name) {
		return nil, fmt.Errorf("bad artifact name %q", a.Name)
	}
	path := filepath.Join(c.Dir, m.Version, a.Name)
	if f, err := os.Open(path); err == nil {
		if _, err := readChecked(f, a); err == nil {
			c.Progress.report(Step{Stage: StageVerify, Detail: a.Name + " (downloaded before): sha256 " + short(a.SHA256)})
			_, _ = f.Seek(0, io.SeekStart)
			return f, nil
		}
		_ = f.Close()
	}
	c.Progress.report(Step{Stage: StageDownload, Total: a.Size, Detail: a.Name})
	r, err := c.Source.Open(ctx, a.Name)
	if err != nil {
		return nil, err
	}
	body, err := readChecked(&counting{r: r, total: a.Size, name: a.Name, p: c.Progress}, a)
	_ = r.Close()
	if err != nil {
		return nil, err
	}
	c.Progress.report(Step{Stage: StageVerify, Detail: a.Name + ": sha256 " + short(a.SHA256)})
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := atomicfile.Write(path, body, 0o644); err != nil {
		return nil, err
	}
	return os.Open(path)
}

// ErrUpToDate is Check finding nothing newer.
var ErrUpToDate = errors.New("already up to date")

// Check is the newest verified release on channel newer than current.
func Check(ctx context.Context, src Source, keys []ed25519.PublicKey, channel, current string) (Release, Manifest, error) {
	rel, err := src.Latest(ctx, channel)
	if err != nil {
		return Release{}, Manifest{}, err
	}
	m, err := rel.Verify(keys)
	if err != nil {
		return Release{}, Manifest{}, err
	}
	if !Newer(m.Version, current) {
		return Release{}, Manifest{}, ErrUpToDate
	}
	return rel, m, nil
}

// short is a checksum cut for showing.
func short(sum string) string { return sum[:min(len(sum), 12)] }
