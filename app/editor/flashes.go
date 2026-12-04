package editor

import (
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/plugin"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/vim"
)

const (
	jumpFlashTime = 450 * time.Millisecond
	// yankFlashKept is how long a yank's flash is kept as a decoration, past its fade.
	yankFlashKept = time.Second
)

// yankFlash is the latest yank in a buffer, flashed by the yank.flash decorations until it's kept its time or the
// buffer changes.
type yankFlash struct {
	ev      kit.TextYankPost
	seq     int
	seen    bool // by Decorate, which sets at and version
	at      time.Time
	version uint64
}

// yankFlashes flashes the text of each yank (editor.yank_flash), as nvim's highlight-on-yank does: a hook on
// TextYankPost and a decorations provider, as a plugin would.
type yankFlashes struct {
	h    plugin.Host
	last map[string]*yankFlash
	seq  int
}

func (x *Editor) yankFlashes() []registry.Disposable {
	y := &yankFlashes{h: x.h, last: map[string]*yankFlash{}}
	return []registry.Disposable{
		x.h.Option(registry.OptionSpec{Name: "editor.yank_flash", Type: registry.Bool, Default: true, Scopes: registry.ScopeUser,
			Help: "Flash the text a yank copies."}),
		x.h.Option(registry.OptionSpec{Name: "editor.jump_flash", Type: registry.Bool, Default: true, Scopes: registry.ScopeUser,
			Help: "Flash the line the cursor lands on after a jump of more than a screen."}),
		registry.On(x.h, registry.Hook{Kind: registry.Observe, Label: "flash the yanked text (editor.yank_flash)"},
			func(_ registry.Ctx, ev *kit.TextYankPost) (registry.Verdict, error) {
				if on, ok := registry.Option[bool](y.h.Options(), "editor.yank_flash", registry.At{Buffer: ev.Buf}); ok && !on {
					return registry.Verdict{}, nil
				}
				y.seq++
				y.last[ev.Buf] = &yankFlash{ev: *ev, seq: y.seq}
				y.h.RefreshDecorations("yank.flash")
				return registry.Verdict{}, nil
			}),
		x.h.Decoration("yank.flash", uireg.KeyedDecorations{Key: y.key, Make: y.decorations}),
	}
}

type yankFlashKey struct {
	seq     int
	version uint64
	top     int
	bottom  int
}

func (y *yankFlashes) key(ctx uireg.DecorationCtx) any {
	f := y.last[ctx.Name]
	if f == nil {
		return nil
	}
	return yankFlashKey{f.seq, ctx.Snap.Version(), ctx.Top, ctx.Bottom}
}

func (y *yankFlashes) decorations(ctx uireg.DecorationCtx) []uireg.Decoration {
	f := y.last[ctx.Name]
	if f == nil {
		return nil
	}
	if !f.seen {
		f.seen, f.at, f.version = true, ctx.Now, ctx.Snap.Version()
	}
	if f.version != ctx.Snap.Version() || ctx.Now.Sub(f.at) >= yankFlashKept {
		delete(y.last, ctx.Name)
		return nil
	}
	ctx.RefreshAt(f.at.Add(yankFlashKept))
	ev, call := f.ev, yankFlashCall{ctx.Name, f.seq}
	var out []uireg.Decoration
	for l := max(ev.StartLine, ctx.Top); l <= ev.EndLine && l < ctx.Bottom; l++ {
		if ev.Linewise {
			out = append(out, uireg.Decoration{Kind: uireg.LineBg, Line: l, Style: "accent", Flash: call})
			continue
		}
		from, to := 0, len(ctx.Snap.Line(l))
		if l == ev.StartLine {
			from = ev.StartCol
		}
		if l == ev.EndLine {
			to = ev.EndCol
		}
		if to > from {
			out = append(out, uireg.Decoration{Kind: uireg.Highlight, Line: l, From: from, To: to, Style: "accent", Flash: call})
		}
	}
	return out
}

type yankFlashCall struct {
	buf string
	seq int
}

// landing is where a window's cursor was last frame, and the latest jump of more than a screen it made.
type landing struct {
	seen bool
	buf  string
	line int
	seq  int
	to   int // the line it landed on; -1 for none
}

type landingCall struct {
	win vim.WindowID
	seq int
}

// landed adds a flash on the line the cursor of window p landed on, after a jump of more than a screen in the same
// buffer, or into another one away from its top (editor.jump_flash).
func (x *Editor) landed(c *ui.Ctx, p vim.Pane, rows int, decor map[int][]uireg.Decoration) map[int][]uireg.Decoration {
	if on, ok := registry.Option[bool](x.h.Options(), "editor.jump_flash", registry.At{Buffer: p.Name()}); ok && !on {
		return decor
	}
	l := ui.State[landing](c, ui.Child(c.ID(), landingKey{}))
	cur := p.Cursor().Line
	switch {
	case !l.seen:
		l.to = -1
	case l.buf == p.Name() && max(cur-l.line, l.line-cur) > rows, l.buf != p.Name() && cur > 0:
		l.seq++
		l.to = cur
	}
	l.seen, l.buf, l.line = true, p.Name(), cur
	if l.to >= 0 {
		if decor == nil {
			decor = map[int][]uireg.Decoration{}
		}
		decor[l.to] = append(decor[l.to], uireg.Decoration{Kind: uireg.LineBg, Line: l.to, Style: "accent",
			Flash: landingCall{p.ID(), l.seq}, FlashFor: jumpFlashTime})
	}
	return decor
}

type landingKey struct{}
