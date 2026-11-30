package github

import (
	"context"
	"fmt"
	"net/url"
)

// Person is someone who can be asked to review, or a team ("@org/team") with its name.
type Person struct {
	Login string `json:"login"`
	Name  string `json:"name,omitempty"`
	Team  bool   `json:"team,omitempty"`
}

// maxPeoplePages are the most pages of 100 a listing of people reads.
const maxPeoplePages = 30

type login struct {
	Login string `json:"login"`
}

func (a API) People(ctx context.Context, repo Repo) ([]Person, error) {
	org := "orgs/" + url.PathEscape(repo.Owner)
	members, err := pages[login](ctx, a, org+"/members")
	if NotFound(err) {
		return a.collaborators(ctx, repo)
	}
	if err != nil {
		return nil, err
	}
	out := people(members)
	teams, err := pages[struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	}](ctx, a, org+"/teams")
	if err != nil {
		return out, nil
	}
	for _, t := range teams {
		out = append(out, Person{Login: "@" + repo.Owner + "/" + t.Slug, Name: t.Name, Team: true})
	}
	return out, nil
}

// collaborators are who a user's own repo can ask; just its owner when the caller can't list them.
func (a API) collaborators(ctx context.Context, repo Repo) ([]Person, error) {
	cs, err := pages[login](ctx, a, repoPath(repo, "collaborators"))
	if err != nil || len(cs) == 0 {
		return []Person{{Login: repo.Owner}}, nil
	}
	return people(cs), nil
}

func people(ls []login) []Person {
	out := make([]Person, 0, len(ls))
	for _, l := range ls {
		out = append(out, Person{Login: l.Login})
	}
	return out
}

// pages reads a listing a page of 100 at a time, up to maxPeoplePages.
func pages[T any](ctx context.Context, a API, path string) ([]T, error) {
	var all []T
	for page := 1; page <= maxPeoplePages; page++ {
		var got []T
		if err := a.T.Do(ctx, "GET", fmt.Sprintf("%s?per_page=100&page=%d", path, page), nil, &got); err != nil {
			return all, err
		}
		all = append(all, got...)
		if len(got) < 100 {
			break
		}
	}
	return all, nil
}
