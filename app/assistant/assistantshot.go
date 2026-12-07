package assistant

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
)

// shotEdge is the longest a screenshot's edge is sent at.
const shotEdge = 1568

func (x *Assistant) shotTool() registry.AgentTool {
	return registry.AgentTool{Name: "screenshot", ReadOnly: true, Reads: "the window", Run: x.toolScreenshot,
		Desc: "A picture of Oriel's window as it is now, without your own window and face, with the pointer marked by a ring, and a map of what's where: each pane's place and what it holds, and the file and line the editor is on. Take one when the user says \"this\", \"here\" or \"on screen\" and where doesn't settle it."}
}

// shotPane is a pane in a shot's map.
type shotPane struct {
	View    string `json:"view"`
	Title   string `json:"title,omitempty"`
	Project string `json:"project,omitempty"`
	Rect    string `json:"rect"` // x,y w×h in the picture's pixels
}

func (x *Assistant) toolScreenshot(ctx registry.Ctx, _ registry.Args) (any, error) {
	var img *image.RGBA
	var panes []shotPane
	var ptr render.Point
	var over bool
	var where whereLine
	var rects []render.Rect
	err := kit.OnLoop(ctx, x.h, func() {
		x.shooting = true
		img = x.h.Shot(nil)
		x.shooting = false
		if u := x.h.UI(); u != nil {
			ptr, over = u.PointerAt()
		}
		for _, v := range x.h.Layout().Visible() {
			if r, ok := x.h.PaneRect(v); ok {
				panes = append(panes, shotPane{View: v.ID, Title: v.Title, Project: v.Project})
				rects = append(rects, r)
			}
		}
		where = x.whereNow()
	})
	if err != nil {
		return nil, err
	}
	if img == nil {
		return nil, errors.New("there's no window to take a picture of")
	}
	if over {
		markPointer(img, image.Pt(int(ptr.X), int(ptr.Y)))
	}
	scale := 1.0
	if b := img.Bounds(); max(b.Dx(), b.Dy()) > shotEdge {
		scale = float64(shotEdge) / float64(max(b.Dx(), b.Dy()))
		img = shrink(img, scale)
	}
	for i, r := range rects {
		k := float32(scale)
		panes[i].Rect = fmt.Sprintf("%.0f,%.0f %.0f×%.0f", r.Min.X*k, r.Min.Y*k, r.Dx()*k, r.Dy()*k)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "The window, %d×%d.\n", img.Bounds().Dx(), img.Bounds().Dy())
	if over {
		fmt.Fprintf(&b, "The pointer is at %d,%d, marked with a ring.\n", int(float64(ptr.X)*scale), int(float64(ptr.Y)*scale))
	} else {
		b.WriteString("The pointer is outside the window.\n")
	}
	if where.File != "" {
		fmt.Fprintf(&b, "The editor is on %s:%d", where.File, where.Line)
		if where.FileIn != "" {
			fmt.Fprintf(&b, " in %s", where.FileIn)
		}
		b.WriteString(".\n")
	}
	if where.Name != "" {
		fmt.Fprintf(&b, "The session in front is %s (%s).\n", where.Name, where.Session)
	}
	if len(panes) == 0 {
		b.WriteString("No panes: a page such as Home fills the window.\n")
	} else {
		b.WriteString("Panes, in the picture's pixels:\n")
	}
	for _, p := range panes {
		fmt.Fprintf(&b, "- %s", p.View)
		if p.Title != "" {
			fmt.Fprintf(&b, " %q", p.Title)
		}
		if p.Project != "" {
			fmt.Fprintf(&b, " in %s", p.Project)
		}
		fmt.Fprintf(&b, " at %s\n", p.Rect)
	}
	var enc bytes.Buffer
	if err := png.Encode(&enc, img); err != nil {
		return nil, err
	}
	return agent.ImageResult(b.String(), agent.ToolImage{MIME: "image/png", Data: enc.Bytes()}), nil
}

// markPointer draws a ring round p.
func markPointer(img *image.RGBA, p image.Point) {
	ring := color.RGBA{R: 0xff, G: 0x2d, B: 0x9b, A: 0xff}
	for dy := -9; dy <= 9; dy++ {
		for dx := -9; dx <= 9; dx++ {
			if d := dx*dx + dy*dy; d >= 6*6 && d <= 9*9 {
				if q := p.Add(image.Pt(dx, dy)); q.In(img.Bounds()) {
					img.SetRGBA(q.X, q.Y, ring)
				}
			}
		}
	}
}

// shrink scales img down by s (< 1), averaging the pixels each new one covers.
func shrink(img *image.RGBA, s float64) *image.RGBA {
	b := img.Bounds()
	w, h := max(1, int(float64(b.Dx())*s)), max(1, int(float64(b.Dy())*s))
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		y0, y1 := b.Min.Y+y*b.Dy()/h, b.Min.Y+max((y+1)*b.Dy()/h, y*b.Dy()/h+1)
		for x := range w {
			x0, x1 := b.Min.X+x*b.Dx()/w, b.Min.X+max((x+1)*b.Dx()/w, x*b.Dx()/w+1)
			var r, g, bl, a, n uint32
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					c := img.RGBAAt(sx, sy)
					r, g, bl, a, n = r+uint32(c.R), g+uint32(c.G), bl+uint32(c.B), a+uint32(c.A), n+1
				}
			}
			out.SetRGBA(x, y, color.RGBA{R: uint8(r / n), G: uint8(g / n), B: uint8(bl / n), A: uint8(a / n)})
		}
	}
	return out
}
