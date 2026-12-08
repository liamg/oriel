package agent

import (
	"bytes"
	"testing"
)

func TestImageResults(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G'}
	text, imgs := ResultParts(ImageResult("the window", ToolImage{MIME: "image/png", Data: png}))
	if text != "the window" || len(imgs) != 1 || imgs[0].MIME != "image/png" || !bytes.Equal(imgs[0].Data, png) {
		t.Errorf("round trip: %q %+v", text, imgs)
	}
	if text, imgs := ResultParts("plain"); text != "plain" || imgs != nil {
		t.Errorf("plain: %q %v", text, imgs)
	}
}
