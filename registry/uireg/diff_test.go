package uireg_test

import (
	"slices"
	"testing"

	"github.com/liamg/oriel/registry/uireg"
)

// A diff's files go in the first order that has one for its work tree, the files it leaves out after, as they were;
// an order that panics, or has none, leaves them be.
func TestOrderFiles(t *testing.T) {
	r := uireg.New()
	r.Contribute(uireg.FileOrder{Name: "a-panics", Order: func(string) []string { panic("no") }})
	r.Contribute(uireg.FileOrder{Name: "b-review", Order: func(root string) []string {
		if root != "/pr" {
			return nil
		}
		return []string{"docs/limits.md", "bucket.go"}
	}})
	files := []string{"bucket.go", "bucket_test.go", "docs/limits.md", "main.go"}
	if got := uireg.OrderFiles(r, "/pr", files); !slices.Equal(got, []string{"docs/limits.md", "bucket.go", "bucket_test.go", "main.go"}) {
		t.Errorf("in the review's order: %q", got)
	}
	if got := uireg.OrderFiles(r, "/work", files); !slices.Equal(got, files) {
		t.Errorf("with no order for the tree: %q", got)
	}
}
