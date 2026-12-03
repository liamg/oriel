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

// A review item's words are the newest outgoing part on its thread, over the user's own words written before it; a
// rewording waits for the user, and what they settle stays until a newer part comes.
func TestReviewPickCurrent(t *testing.T) {
	th := Thread{ID: "t", Comments: []Comment{
		{ID: "f", Author: AuthorAgent, Outgoing: "first"},
		{ID: "q", Author: AuthorYou, Body: "really?"},
		{ID: "r", Author: AuthorAgent, Body: "a note", Outgoing: "second"},
		{ID: "n", Author: AuthorAgent, Body: "just a note"},
		{ID: "w", Author: AuthorYou, Body: "This is a rework request"},
		{ID: "x", Author: AuthorAgent, Outgoing: "reworded"},
	}}
	for _, tc := range []struct {
		name string
		p    ReviewPick
		want int
	}{
		{"the newest part", ReviewPick{}, 5},
		{"a rewording waits for the user", ReviewPick{Rework: "t", ReworkAt: 5}, 2},
		{"your words, settled after the parts", ReviewPick{Body: "mine", Upto: "x"}, -1},
		{"your words, with a newer part since", ReviewPick{Body: "mine", Upto: "n"}, 5},
		{"a rewording kept out, the reply before it settled", ReviewPick{Body: "second", From: "r", Upto: "x"}, 2},
		{"a rewording used", ReviewPick{Body: "reworded", From: "x", Upto: "x"}, 5},
	} {
		if got := tc.p.Current(th); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
	if (ReviewPick{}).Uses(Thread{Comments: []Comment{{ID: "f", Author: AuthorAgent, Body: "an older finding"}}}, Comment{ID: "f"}) {
		t.Error("a finding with no outgoing part has its words used")
	}
}
