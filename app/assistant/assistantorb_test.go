package assistant

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/render/snapshot"
)

// The Orb's poses, as the buddy and as the window's and the log's faces draw them, at 2×: idle, looking (a hand
// pointing), alert (amber eyes), happy (^ ^, both hands up) and talking.
func TestOrbPoses(t *testing.T) {
	pal := orbPalette{Face: render.Color{R: 0x1d, G: 0x1b, B: 0x18, A: 255}, Ring: render.Color{R: 0xb3, G: 0x8a, B: 0xf0, A: 255},
		Eye: render.Color{R: 0x9e, G: 0xe8, B: 0xd8, A: 255}, Alert: render.Color{R: 0xf0, G: 0xb0, B: 0x40, A: 255}, Smile: render.Color{R: 0xb3, G: 0x8a, B: 0xf0, A: 255}}
	buddy := func(p orbPose) orbPose {
		p.W, p.H, p.Hands, p.Spec, p.Palette = 192, 144, true, true, pal
		if !p.Happy {
			p.Open = 8
		}
		return p
	}
	head := func(px int, p orbPose) orbPose {
		p.W, p.H, p.Palette, p.Open = px, px, pal, 8
		return p
	}
	rows := [][]orbPose{
		{buddy(orbPose{}), buddy(orbPose{Yaw: 25, Pitch: 10, Gesture: handsPoint, Point: 3}), buddy(orbPose{Alert: true, Yaw: -20}),
			buddy(orbPose{Happy: true, Bounce: 8, Gesture: handsCheer, Phase: 3}), buddy(orbPose{Talk: 3, Gesture: handsWave, Phase: 4})},
		{head(36, orbPose{}), head(36, orbPose{Alert: true}), head(36, orbPose{Happy: true}), head(44, orbPose{}), head(44, orbPose{Yaw: 28})},
	}
	sheet := image.NewRGBA(image.Rect(0, 0, 5*200, 150+60))
	draw.Draw(sheet, sheet.Bounds(), image.NewUniform(color.RGBA{0x1d, 0x1b, 0x18, 255}), image.Point{}, draw.Src)
	for j, row := range rows {
		for i, p := range row {
			img := drawOrb(p)
			draw.Draw(sheet, img.Bounds().Add(image.Pt(i*200, j*150)), img, image.Point{}, draw.Over)
		}
	}
	snapshot.GoldenPNG(t, "testdata/orb-poses.png", sheet, 0.02, 0.001)
}

// A pose draws the same pixels each time, and the cache gives back the same picture for it.
func TestOrbIsDeterministic(t *testing.T) {
	p := orbPose{W: 64, H: 48, Hands: true, Open: 8, Yaw: 12, Gesture: handsWave, Phase: 5}
	a, b := drawOrb(p), drawOrb(p)
	if string(a.Pix) != string(b.Pix) {
		t.Fatal("the same pose drew different pixels")
	}
	var oc orbCache
	if oc.get(p) != oc.get(p) {
		t.Error("the cache drew the pose twice")
	}
	for i := range orbCacheSize + 2 {
		p.Yaw = int8(i)
		oc.get(p)
	}
	if len(oc.keys) != orbCacheSize {
		t.Errorf("the cache keeps %d", len(oc.keys))
	}
}
