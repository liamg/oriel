package app_test

import (
	"testing"

	"github.com/liamg/oriel/app/apptest"
)

// A Home section's text selects: what a setting does, an error a section shows.
func TestAHomeSectionsTextSelects(t *testing.T) {
	s := apptest.New(t, apptest.Options{})
	s.Run("settings.open", nil)
	s.Quiet()
	if got := s.SelectAcross("Minutes of quiet"); got == "" {
		t.Errorf("a drag across what a setting does selected nothing")
	}
}
