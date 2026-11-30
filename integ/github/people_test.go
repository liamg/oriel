package github_test

import (
	"context"
	"slices"
	"testing"

	gh "github.com/liamg/oriel/integ/github"
	"github.com/liamg/oriel/integ/github/ghtest"
)

// Who a PR can ask to review: an org's members and its teams; a user's own repo, its collaborators.
//
// ref:   github-rest/people.json
// quote: "List all users who are members of an organization."
// ref:   github-rest/people.json
// quote: "Lists all teams in an organization that are visible to the authenticated user."
func TestPeople(t *testing.T) {
	for _, transport := range []string{"http", "cli"} {
		t.Run(transport, func(t *testing.T) {
			s := ghtest.New(t)
			c := client(t, transport, s)
			ctx := context.Background()
			s.AddMember("acme", "priya-k")
			s.AddMember("acme", "jkowalski")
			s.AddTeam("acme/platform", "priya-k")
			ps, err := c.People(ctx, acme)
			if err != nil {
				t.Fatal(err)
			}
			want := []gh.Person{{Login: "priya-k"}, {Login: "jkowalski"}, {Login: "@acme/platform", Name: "platform", Team: true}}
			if !slices.Equal(ps, want) {
				t.Errorf("acme's people %+v, want %+v", ps, want)
			}
			mine, err := c.People(ctx, gh.Repo{Owner: "you", Name: "dotfiles"})
			if err != nil || !slices.Equal(mine, []gh.Person{{Login: "you"}}) {
				t.Errorf("a user's own repo: %+v, %v; want its collaborators", mine, err)
			}
		})
	}
}
