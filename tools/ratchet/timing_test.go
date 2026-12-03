package ratchet

import (
	"go/ast"
	"strings"
	"testing"
)

// A loop that yields or watches the wall clock until something happens is a spin-wait; one that runs work until told
// to stop, or a loop inside a func literal it starts, isn't counted for it.
func TestSpinWaits(t *testing.T) {
	f := parsed(t, "p/a_test.go", `package p

func TestA(t *testing.T) {
	for !ready() {
		runtime.Gosched()
	}
	for deadline := time.Now().Add(time.Second); !ready(); {
		if time.Now().After(deadline) {
			t.Fatal("never")
		}
	}
	for {
		select {
		case <-stop:
			return
		default:
		}
		work()
	}
	for range 3 {
		go func() {
			for !ready() {
				runtime.Gosched()
			}
		}()
	}
}
`)
	if got := SpinWaits([]File{f}); len(got) != 3 {
		t.Errorf("got %d spin-waits, want 3: %v", len(got), got)
	}
}

// A test that measures the machine is a …Budget behind the perf tag, and every test there is one, so make perf
// (-tags perf -run 'Budget$') runs them all and go test ./... none.
func TestBudgetsAreBehindThePerfTag(t *testing.T) {
	files, err := ParseAll(repoRoot(t), ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range without(tests(files), "vendor/", "third_party/") {
		perf := buildTag(f, "perf")
		for _, d := range f.AST.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") || fn.Name.Name == "TestMain" {
				continue
			}
			switch budget := strings.HasSuffix(fn.Name.Name, "Budget"); {
			case budget && !perf:
				t.Errorf("%s: %s is a budget outside a perf-tagged file", pos(f, fn), fn.Name.Name)
			case perf && !budget:
				t.Errorf("%s: %s is in a perf-tagged file but not named …Budget, so make perf skips it", pos(f, fn), fn.Name.Name)
			}
		}
	}
}

// A timing hit marked "//oriel:realtime <reason>", on its line or the one above, isn't counted; a mark with no reason
// is.
func TestRealtimeMarks(t *testing.T) {
	f := parsed(t, "p/a_test.go", `package p

func TestA(t *testing.T) {
	<-time.After(time.Second) //oriel:realtime the timeout under test is the system's
	//oriel:realtime a kernel timer, measured as it fires
	time.Sleep(time.Millisecond)
	time.Sleep(time.Millisecond) //oriel:realtime
	time.Sleep(time.Millisecond)
}
`)
	hits := append(AnyPkgSelectors([]File{f}, "time", "After"), PkgSelectors([]File{f}, "time", "Sleep")...)
	if got := Realtime([]File{f}, hits); len(got) != 2 {
		t.Errorf("counted %d, want the 2 unmarked: %v", len(got), got)
	}
}
