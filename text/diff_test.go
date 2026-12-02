package text

import (
	"bytes"
	"math/rand/v2"
	"slices"
	"testing"
)

// A text read again over a buffer changes only what differs: anchors in what stays keep their places as lines come
// and go around them and a line changes beside them, and the same text changes nothing.
func TestDiffLeavesWhatStays(t *testing.T) {
	old := "package pricing\n\nfunc roundHalfEven() {\n\tfloor := scaled.Floor()\n\treturn floor\n}\n"
	b := New([]byte(old), Author{})
	s := b.Snapshot()
	if rs := s.Diff([]byte(old)); len(rs) != 0 {
		t.Fatalf("the same text: %v", rs)
	}
	floor := b.Anchor(s.LineStart(3), Left)
	name := b.Anchor(s.LineStart(3)+len("\tfloor"), Left)
	end := b.Anchor(s.LineStart(5), Left)
	now := "package pricing\n\nimport \"math\"\n\nfunc roundHalfEven() {\n\tfloor := math.Floor(scaled)\n}\n"
	apply(t, b, Author{Kind: File}, s.Diff([]byte(now))...)
	wantText(t, b, now)
	s = b.Snapshot()
	for _, a := range []struct {
		name string
		id   AnchorID
		want int
	}{
		{"a line's start", floor, s.LineStart(5)},
		{"a column the change is after", name, s.LineStart(5) + len("\tfloor")},
		{"a line after a deleted one", end, s.LineStart(6)},
	} {
		if got, _ := b.Resolve(a.id); got != a.want {
			t.Errorf("%s: %d (%s), want %d (%s)", a.name, got, s.PosAt(got), a.want, s.PosAt(a.want))
		}
	}
}

// Diff turns any text into any other, broken UTF-8 included, in one edit the buffer takes.
func TestDiffTurnsATextIntoAnother(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	s := randSource{r}
	for i := range 5000 {
		a := genText(s, 80)
		b := genText(s, 80)
		if i%2 == 0 {
			b = similar(s, a)
		}
		buf := New(a, Author{})
		rs := buf.Snapshot().Diff(b)
		if _, err := buf.Apply(Edit{Ranges: rs}); err != nil {
			t.Fatalf("case %d, %q → %q: %v: %v", i, a, b, rs, err)
		}
		if got := buf.Snapshot().Bytes(); !bytes.Equal(got, b) {
			t.Fatalf("case %d, %q → %q: %v gave %q", i, a, b, rs, got)
		}
	}
}

// similar is a with some of its lines dropped, changed or added to.
func similar(s source, a []byte) []byte {
	var out [][]byte
	for _, l := range splitLines(a) {
		switch s.intn(6) {
		case 0:
		case 1:
			out = append(out, genText(s, 8))
		case 2:
			out = append(out, append(genText(s, 8), '\n'), []byte(l))
		default:
			out = append(out, []byte(l))
		}
	}
	return slices.Concat(out...)
}
