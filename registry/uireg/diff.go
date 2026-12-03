package uireg

import (
	"cmp"
	"slices"
	"strings"

	"github.com/liamg/oriel/registry"
)

// FileOrder orders the files of a work tree's diff, for reading: the diff lists them so, and ]f and R move through
// them so. Order runs on the app's loop as the diff is drawn; it answers nil when it has no order for root.
type FileOrder struct {
	Name   string
	Order  func(root string) []string // paths in the repo, the first to read first
	Source string
}

func (FileOrder) ContributionKind() string   { return "diff.file.order" }
func (o FileOrder) ContributionName() string { return o.Name }

// OrderFiles sorts paths, a work tree's at root, by the first FileOrder (by name) that has an order for it: the files
// it names first, in its order, then the rest as they were. One that panics has none.
func OrderFiles(r registry.Contributions, root string, paths []string) []string {
	os := registry.ContributionsOf[FileOrder](r)
	slices.SortFunc(os, func(a, b FileOrder) int { return strings.Compare(a.Name, b.Name) })
	for _, o := range os {
		if o.Order == nil {
			continue
		}
		var order []string
		registry.IgnorePanic(func() { order = o.Order(root) })
		if len(order) == 0 {
			continue
		}
		at := make(map[string]int, len(order))
		for i, p := range order {
			if _, seen := at[p]; !seen {
				at[p] = i
			}
		}
		rank := func(p string) int {
			if i, ok := at[p]; ok {
				return i
			}
			return len(order)
		}
		out := slices.Clone(paths)
		slices.SortStableFunc(out, func(a, b string) int { return cmp.Compare(rank(a), rank(b)) })
		return out
	}
	return paths
}
