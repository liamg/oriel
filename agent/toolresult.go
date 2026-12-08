package agent

import (
	"encoding/json"
	"strings"
)

// A tool's answer is text. One that carries pictures too is ImageResult's encoding of both: an MCP server gives it as
// text and image content (ResultParts), and whatever reads it as text sees only the text.

const resultMark = "\x00oriel.result\x00"

// ToolImage is a picture in a tool's answer.
type ToolImage struct {
	MIME string `json:"mime"` // "image/png"
	Data []byte `json:"data"`
}

type toolResult struct {
	Text   string      `json:"text"`
	Images []ToolImage `json:"images"`
}

// ImageResult is an answer of text and pictures.
func ImageResult(text string, imgs ...ToolImage) string {
	b, err := json.Marshal(toolResult{Text: text, Images: imgs})
	if err != nil {
		return text
	}
	return resultMark + string(b)
}

// ResultParts are an answer's text and pictures: the text alone for a plain one.
func ResultParts(s string) (string, []ToolImage) {
	rest, ok := strings.CutPrefix(s, resultMark)
	if !ok {
		return s, nil
	}
	var r toolResult
	if json.Unmarshal([]byte(rest), &r) != nil {
		return s, nil
	}
	return r.Text, r.Images
}
