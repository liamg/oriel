package api

import (
	"fmt"

	"github.com/liamg/oriel/registry/uireg"
	"github.com/liamg/oriel/script"
)

//oriel:api name=diff cap=ui
type Diff struct{ a *APIs }

//oriel:api doc="Order the files of a work tree's diff, for reading: { name, order = fn(root) }. order returns the paths in the repo, the first to read first, or nil when it has none for root; the diff lists them so, the files it leaves out after, and ]f and R move through them so. The first by name with an order for a work tree has it. It runs as the diff draws, so answer from what you have."
func (d Diff) Order(spec script.Table, where string) error {
	fn, _ := spec["order"].(*script.Fn)
	o := uireg.FileOrder{Name: str(spec, "name"), Source: where}
	if o.Name == "" || fn == nil {
		return fmt.Errorf("a diff order needs a name and an order function")
	}
	o.Order = func(root string) []string {
		out, ok := d.a.contributed(o.ContributionKind(), o.Name, fn, root)
		if !ok || len(out) == 0 {
			return nil
		}
		list, _ := out[0].([]any)
		var paths []string
		for _, it := range list {
			if p, ok := it.(string); ok && p != "" {
				paths = append(paths, p)
			}
		}
		return paths
	}
	d.a.own(d.a.Host.Contribute(o))
	return nil
}
