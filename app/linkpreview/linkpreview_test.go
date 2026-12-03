package linkpreview_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/ui/widget"
)

// site is a web server of a page with a card's tags and their picture, a bare picture, and a page with none; hits
// counts its requests.
func site(t *testing.T) (*httptest.Server, *atomic.Int32) {
	var hits atomic.Int32
	pic := func(w, h int) []byte {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := range img.Pix {
			img.Pix[i] = 0x80
		}
		img.Set(0, 0, color.RGBA{R: 255, A: 255})
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/post", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><html><head><title>Fallback</title>
			<meta property="og:site_name" content="Example Blog">
			<meta property="og:title" content="Rate limits, explained">
			<meta property="og:description" content="How a token bucket keeps one key from starving the rest.">
			<meta property="og:image" content="/card.png"></head><body>…</body></html>`)
	})
	mux.HandleFunc("/card.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pic(1200, 630))
	})
	mux.HandleFunc("/cat.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pic(64, 48))
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("User-Agent") != "Oriel link preview" || r.Header.Get("Cookie") != "" {
			http.Error(w, "unexpected client", http.StatusBadRequest)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

// linkScene is a request whose comment, body, has links, opened.
func linkScene(t *testing.T, body string) *apptest.Scene {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("# Notes\n\nIntro.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := apptest.ThreadsScene(t, apptest.Options{WorkDir: dir}, [4]string{"notes.md", "3", "Intro.", body})
	s.Run("request.open", registry.Args{"thread": "t000000"})
	s.Quiet()
	return s
}

// rest puts the pointer on the link named name, and lets it rest there until its card opens.
func rest(s *apptest.Scene, name string) {
	s.T.Helper()
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.Node(name).Bounds)})
	s.Frame()
	s.Advance(widget.LinkRest)
	s.Frame()
}

// Resting the pointer on a link to a web page shows its card: the site, title, description and picture its head
// offers, fetched with no cookies and a user agent that names no one; a link to a picture shows the picture.
func TestALinksCardShowsThePage(t *testing.T) {
	srv, hits := site(t)
	s := linkScene(t, fmt.Sprintf("See [the post](%s/post) and [the cat](%s/cat.png).", srv.URL, srv.URL))
	if err := s.Registry().Options().Set("ui.link_preview", registry.LayerUser, registry.At{}, "all"); err != nil { // the test server is on this machine
		t.Fatal(err)
	}
	s.Frame()
	if hits.Load() != 0 {
		t.Fatal("a link was fetched before the pointer rested on it")
	}
	rest(s, "the post")
	s.Until("the page's card", func() bool {
		return s.Has("EXAMPLE BLOG · 127.0.0.1", "Rate limits, explained", "How a token bucket keeps one key", srv.URL+"/post") &&
			s.Find("Rate limits, explained") != nil
	})
	if s.Has("Fallback") {
		t.Error("the card took <title> over og:title")
	}
	if n := s.FindRole(render.RoleImage, "Rate limits, explained"); n == nil || n.Bounds.Dx() > 320 {
		t.Errorf("the page's picture in its card: %+v", n)
	}
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: render.Point{X: 5, Y: 600}})
	s.Until("the card gone", func() bool { return !s.Has("Rate limits, explained") })

	rest(s, "the cat")
	s.Until("the picture's card", func() bool {
		return s.Has("127.0.0.1 · PICTURE", "cat.png") && s.FindRole(render.RoleImage, "cat.png") != nil
	})
	before := hits.Load()
	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: render.Point{X: 5, Y: 600}})
	s.Frame()
	rest(s, "the post")
	s.Until("the page's card again", func() bool { return s.Has("Rate limits, explained") })
	if hits.Load() != before {
		t.Error("a link looked up before was fetched again")
	}
}

// By default a link to this machine or a private network isn't fetched: its card shows only the address. Off, no link
// is looked up at all.
func TestALinkToThisMachineIsntFetched(t *testing.T) {
	srv, hits := site(t)
	s := linkScene(t, fmt.Sprintf("See [the post](%s/post).", srv.URL))
	rest(s, "the post")
	s.Until("the card, the address alone", func() bool { return s.Has(srv.URL+"/post") && !s.Has("Looking it up…") })
	if hits.Load() != 0 || s.Has("Rate limits, explained") {
		t.Errorf("a link to this machine was fetched (%d requests)", hits.Load())
	}

	off := linkScene(t, fmt.Sprintf("See [the post](%s/post).", srv.URL))
	if err := off.Registry().Options().Set("ui.link_preview", registry.LayerUser, registry.At{}, "off"); err != nil {
		t.Fatal(err)
	}
	off.Frame()
	off.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(off.Node("the post").Bounds)})
	off.Frame()
	off.Advance(widget.LinkRest)
	off.Frame()
	off.Quiet()
	if off.Has("Looking it up…") || hits.Load() != 0 {
		t.Errorf("with previews off a link was looked up (%d requests)", hits.Load())
	}
}

// A plugin says where its own links lead with oriel.link.preview, ahead of the page's card by its order.
func TestALuaPluginPreviewsItsLinks(t *testing.T) {
	s := linkScene(t, "See [the runbook](https://wiki.example/runbooks/rate-limits).")
	lua := `oriel.link.preview{ name = "wiki", order = 5,
		match = function(url) return url:find("^https://wiki.example/") ~= nil end,
		preview = function(url) return { kicker = "wiki", title = "Rate limits runbook", text = "What to do when a key is throttled." } end }`
	if err := os.WriteFile(filepath.Join(s.ConfigDir, "init.lua"), []byte(lua), 0o644); err != nil {
		t.Fatal(err)
	}
	s.ReloadLua()
	rest(s, "the runbook")
	s.Until("the plugin's card", func() bool { return s.Has("WIKI", "Rate limits runbook", "What to do when a key is throttled.") })
}
