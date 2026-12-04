package widget

import "github.com/liamg/oriel/ui"

// FitWidth is a box as wide as what it's in gives it, its body built to fit inside its padding: text wrapped to the
// room there is. Before it's laid out the body is built at guess, and the frame asks for another.
func FitWidth(c *ui.Ctx, key any, st ui.Style, guess float32, body func(c *ui.Ctx, width float32)) ui.ID {
	width := guess
	if r, ok := c.Rect(c.Next(key)); ok {
		width = r.Dx() - st.Pad.L - st.Pad.R
	} else {
		c.WakeAt(c.Now())
	}
	st.W = ui.Flex(1)
	return c.Box(key, st, func(c *ui.Ctx) { body(c, max(width, 1)) })
}
