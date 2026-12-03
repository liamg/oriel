package core

import "testing"

// A comment forwards its outgoing part; a draft from before outgoing parts forwards its body, and a note forwards
// nothing.
func TestToSend(t *testing.T) {
	for _, tc := range []struct {
		c    Comment
		want string
	}{
		{Comment{Body: "note", Outgoing: "words", Draft: true}, "words"},
		{Comment{Body: "words", Draft: true}, "words"},
		{Comment{Body: "note"}, ""},
		{Comment{Body: "note", Outgoing: "words"}, "words"},
	} {
		if got := tc.c.ToSend(); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.c, got, tc.want)
		}
	}
}

// A review item's words are its first comment's outgoing part until the pick has words of its own; then those of
// the comment they came from, while they're unchanged.
func TestReviewPickUses(t *testing.T) {
	th := Thread{Comments: []Comment{{ID: "f", Outgoing: "first"}, {ID: "q", Author: AuthorYou, Body: "really?"}, {ID: "r", Outgoing: "second"}}}
	for _, tc := range []struct {
		name string
		p    ReviewPick
		want []bool // f, q, r
	}{
		{"the finding's own", ReviewPick{}, []bool{true, false, false}},
		{"a reply's, used", ReviewPick{Body: "second", From: "r"}, []bool{false, false, true}},
		{"a reply's, edited since", ReviewPick{Body: "second, edited"}, []bool{false, false, false}},
		{"from a reply, changed under it", ReviewPick{Body: "older", From: "r"}, []bool{false, false, false}},
	} {
		for i, c := range th.Comments {
			if got := tc.p.Uses(th, c); got != tc.want[i] {
				t.Errorf("%s: uses %s = %v, want %v", tc.name, c.ID, got, tc.want[i])
			}
		}
	}
}
