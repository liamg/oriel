package apptest

// Submits is a test of a form's submit: it runs act (the click), then watches every frame until done, failing the test
// on any frame where stale holds: the form back, or the state from before, while the submit is on its way or once
// it's done. The app is settled after, and stale must still not hold. A submit shows it's under way until the
// result is in what's drawn, never the form again first.
func (s *Scene) Submits(what string, act func(), stale func() bool, done func() bool) {
	s.T.Helper()
	act()
	seen := false
	check := func(frame int) {
		if !seen && stale() {
			seen = true
			s.T.Errorf("%s: frame %d shows the form or the state from before:\n%s", what, frame, s.Text())
		}
	}
	s.Midway(func() { s.UntilEach(what, check, done) })
	s.Quiet()
	check(-1)
}
