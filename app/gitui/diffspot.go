package gitui

import (
	"encoding/json"
	"strconv"

	"github.com/liamg/oriel/registry/uireg"
)

// diffSpot is where the diff is, for the window's history: the file selected and its line, of the new side.
type diffSpot struct {
	File string `json:"file"`
	Line int    `json:"line,omitempty"`
}

// Spot marks each file selected, and each jump to a line, as a stop of its own in the window's history.
func (v diffView) Spot(instance string) uireg.Spot {
	st := v.x.by[instance]
	if st == nil || st.sel.file == "" {
		return uireg.Spot{}
	}
	s := diffSpot{File: st.sel.file}
	if _, line, _, ok := st.selLine(); ok {
		s.Line = line
	}
	at, _ := json.Marshal(s)
	return uireg.Spot{Mark: st.sel.file + "#" + strconv.Itoa(st.jumped), At: string(at)}
}

// Return selects at's file again, and its line.
func (v diffView) Return(instance, at string) {
	st := v.x.by[instance]
	var s diffSpot
	if st == nil || json.Unmarshal([]byte(at), &s) != nil || s.File == "" {
		return
	}
	st.open[s.File] = true
	st.sel = diffSel{file: s.File, hunk: -1, line: -1}
	st.goLine, st.goOld, st.reveal = s.Line, false, true
	v.x.h.Redraw()
}
