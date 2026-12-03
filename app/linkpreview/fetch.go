package linkpreview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	// The decoders of the pictures a card shows.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

const (
	userAgent  = "Oriel link preview"
	pageMax    = 512 << 10 // the most of a page read for its head
	pictureMax = 8 << 20   // the most of a picture read
	pixelsMax  = 40_000_000
	shrinkTo   = 680 // pictures wider are shrunk to this
)

// fetcher gets what a link leads to: http(s) only, with no cookies and a user agent that names no one, a few redirects,
// bounded in time and size, each a connection of its own that's closed after it. While public says so, it goes direct and never to this machine or a private network, so
// a link in somebody's text can't reach into yours.
type fetcher struct {
	public func() bool
	direct *http.Client
	proxed *http.Client
}

func newFetcher(public func() bool) *fetcher {
	redirects := func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		if !web(req.URL.String()) {
			return errors.New("it redirects off the web")
		}
		return nil
	}
	client := func(proxy func(*http.Request) (*url.URL, error), control func(string, string, syscall.RawConn) error) *http.Client {
		d := &net.Dialer{Timeout: 5 * time.Second, Control: control}
		return &http.Client{Timeout: 12 * time.Second, CheckRedirect: redirects, Transport: &http.Transport{Proxy: proxy, DialContext: d.DialContext,
			TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 8 * time.Second, DisableKeepAlives: true}}
	}
	return &fetcher{public: public, direct: client(nil, publicOnly), proxed: client(http.ProxyFromEnvironment, nil)}
}

// web says u is an http or https address.
func web(u string) bool {
	p, err := url.Parse(u)
	return err == nil && (p.Scheme == "http" || p.Scheme == "https") && p.Host != ""
}

// publicOnly refuses a connection to this machine or a private network.
func publicOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	if !publicAddr(ip) {
		return fmt.Errorf("%s is this machine or a private network's", host)
	}
	return nil
}

// cgnat is the shared address space carriers put between their customers and the internet.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func publicAddr(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !cgnat.Contains(ip)
}

// got is what a link led to: a page's head, or a picture.
type got struct {
	at      *url.URL // where it ended up, after redirects
	page    *pageMeta
	picture image.Image
}

// get fetches u: a page's head, or a picture it is.
func (f *fetcher) get(ctx context.Context, u string) (got, error) {
	resp, err := f.do(ctx, u, "text/html,application/xhtml+xml;q=0.9,image/*;q=0.8,*/*;q=0.1")
	if err != nil {
		return got{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	kind, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	switch {
	case kind == "text/html" || kind == "application/xhtml+xml":
		b, err := io.ReadAll(io.LimitReader(resp.Body, pageMax))
		if err != nil {
			return got{}, err
		}
		m := readHead(string(b))
		return got{at: resp.Request.URL, page: &m}, nil
	case strings.HasPrefix(kind, "image/"):
		img, err := readPicture(resp.Body)
		return got{at: resp.Request.URL, picture: img}, err
	}
	return got{}, fmt.Errorf("%s isn't a page or a picture", cmpOr(kind, "what it gives"))
}

// picture fetches the picture at u, as a page's head named it.
func (f *fetcher) picture(ctx context.Context, u string) (image.Image, error) {
	resp, err := f.do(ctx, u, "image/*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	return readPicture(resp.Body)
}

func (f *fetcher) do(ctx context.Context, u, accept string) (*http.Response, error) {
	if !web(u) {
		return nil, errors.New("not a web address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", accept)
	c := f.proxed
	if f.public() {
		c = f.direct
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("it answered %s", resp.Status)
	}
	return resp, nil
}

// readPicture decodes a PNG, JPEG or GIF of bounded size from r, shrunk to shrinkTo wide.
func readPicture(r io.Reader) (image.Image, error) {
	b, err := io.ReadAll(io.LimitReader(r, pictureMax+1))
	if err != nil {
		return nil, err
	}
	if len(b) > pictureMax {
		return nil, errors.New("the picture is too large")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > pixelsMax {
		return nil, errors.New("the picture is too large")
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return shrink(img, shrinkTo), nil
}

// shrink scales img down to at most w wide, each pixel the average of those it covers.
func shrink(img image.Image, w int) image.Image {
	b := img.Bounds()
	if b.Dx() <= w {
		return img
	}
	h := max(b.Dy()*w/b.Dx(), 1)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		y0, y1 := b.Min.Y+y*b.Dy()/h, b.Min.Y+max((y+1)*b.Dy()/h, y*b.Dy()/h+1)
		for x := range w {
			x0, x1 := b.Min.X+x*b.Dx()/w, b.Min.X+max((x+1)*b.Dx()/w, x*b.Dx()/w+1)
			var r, g, bl, a, n uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := img.At(sx, sy).RGBA()
					r, g, bl, a, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), a+uint64(ca), n+1
				}
			}
			i := out.PixOffset(x, y)
			out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = uint8(r/n>>8), uint8(g/n>>8), uint8(bl/n>>8), uint8(a/n>>8)
		}
	}
	return out
}
