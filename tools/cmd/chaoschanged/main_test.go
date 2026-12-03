package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// A hunk's new lines count, and a hunk that only removes counts the line after it; a deleted file counts for nothing.
func TestChangedLines(t *testing.T) {
	diff := `diff --git a/p/a_test.go b/p/a_test.go
--- a/p/a_test.go
+++ b/p/a_test.go
@@ -3,0 +4,2 @@ func TestA(t *testing.T) {
+	x := 1
+	_ = x
@@ -10 +12,0 @@ func TestB(t *testing.T) {
-	gone()
diff --git a/p/b_test.go b/p/b_test.go
--- a/p/b_test.go
+++ /dev/null
@@ -1,3 +0,0 @@
-package p
`
	want := map[string][]int{"p/a_test.go": {4, 5, 12}}
	if got := ChangedLines(diff); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// A changed Test is touched, and so is every test of its package that names a changed helper; a test elsewhere, or
// in a file for another platform, isn't.
func TestTouched(t *testing.T) {
	root := t.TempDir()
	write := func(path, src string) {
		p := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("p/a_test.go", `package p

import "testing"

func TestA(t *testing.T) {
	helper()
}

func helper() {}

func TestUntouched(t *testing.T) {}
`)
	write("p/b_test.go", `package p

import "testing"

func TestUsesHelper(t *testing.T) { helper() }
`)
	write("p/other_test.go", "//go:build ignore\n\npackage p\n\nfunc TestIgnored(t *testing.T) { helper() }\n")
	write("q/q_test.go", "package q\n\nimport \"testing\"\n\nfunc TestQ(t *testing.T) { helper() }\n")
	got, err := Touched(root, map[string][]int{"p/a_test.go": {6, 9}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"p": {"TestA", "TestUsesHelper"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
