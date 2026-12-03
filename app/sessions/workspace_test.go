package sessions_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/registry"
	"github.com/liamg/oriel/render"
	"github.com/liamg/oriel/sandbox"
)

// imageBackend is rig.EchoBackend with an image: it describes itself, and a rebuild writes its log.
type imageBackend struct {
	rig.EchoBackend
	log string
}

func (b imageBackend) Describe(_ context.Context, root string, _ sandbox.Config) sandbox.Description {
	d := sandbox.Description{Container: "oriel-test", Running: true, Image: "oriel-sandbox:abc", ImageFrom: "the base image",
		Dockerfile: "FROM debian:bookworm-slim\nRUN apt-get install -y ripgrep\n", Built: true,
		Places: map[string]string{sandbox.TmpDir(root): "/tmp/claude-501"}}
	if _, err := os.Stat(b.log); err == nil {
		d.BuildLog = b.log
	}
	return d
}

func (b imageBackend) Rebuild(context.Context, string, sandbox.Config) error {
	return os.WriteFile(b.log, []byte("#1 [internal] load build definition\n#5 DONE 2.1s\n"), 0o600)
}

// The Workspace tab shows where the agent works and where it finds each directory, browses the scratchpad, shows
// the image's Dockerfile and rebuilds it into the build log, and holds the Permissions.
func TestWorkspacePage(t *testing.T) {
	b := imageBackend{log: filepath.Join(t.TempDir(), "build.log")}
	s, _, se := apptest.SandboxedScene(t, b)
	root := se.Dir
	if p, ok := se.Primary(); root == "" && ok {
		root = p.Dir
	}
	if err := os.MkdirAll(sandbox.TmpDir(root), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sandbox.TmpDir(root), "notes.md"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.Run("workspace.open", nil)
	s.Until("the overview", func() bool {
		return s.Has("SESSION", "SANDBOX", "DIRECTORIES", "Scratchpad", "in the sandbox: /tmp/claude-501", "oriel-test · running",
			"oriel-sandbox:abc · the base image", "TEST · RUNNING")
	})

	s.ClickText("FILES")
	s.Until("the scratchpad's file", func() bool { return s.Has("notes.md") })

	s.ClickText("IMAGE")
	s.Until("the Dockerfile", func() bool { return s.Has("RUN apt-get install -y ripgrep") })
	s.Submits("the rebuild", func() { s.ClickText("Rebuild image") },
		func() bool { return s.FindRole(render.RoleButton, "Rebuild image") != nil && !s.Has("#5 DONE 2.1s") },
		func() bool { s.SetNow(s.Now().Add(time.Second)); return s.Has("#5 DONE 2.1s") })

	s.ClickText("PERMISSIONS")
	s.Until("the permissions", func() bool { s.SetNow(s.Now().Add(time.Second)); return s.Has("TOOLS", "NETWORK") })

	if err := s.Registry().Run(context.Background(), "workspace.open", registry.Args{"tab": "nothing"}); err == nil {
		t.Error("opened a tab that isn't there")
	}
}

// Rename… on the overview renames the session in place: its id stays.
func TestWorkspaceRenamesTheSession(t *testing.T) {
	s, _, w := apptest.SandboxedScene(t, imageBackend{log: filepath.Join(t.TempDir(), "build.log")})
	s.Run("workspace.open", nil)
	s.Until("Rename…", func() bool { return s.Has("Rename…") })
	s.ClickText("Rename…")
	s.Until("Cancel", func() bool { return s.Has("Cancel") })
	s.TypeText("Pricing fixes")
	s.Type("CR")
	s.UntilState("the new name", func(st core.State) bool {
		se, ok := st.Session(w.ID)
		return ok && se.Snapshot().Name == "Pricing fixes"
	})
	if st := s.Store().State(); st.Focus != w.ID {
		t.Errorf("the session in front is %q, not %s", st.Focus, w.ID)
	}
	s.Until("the name on the page", func() bool { return s.Has("Pricing fixes", "Rename…") })
}

// Workspace is a tool in the navigator's head, which opens its tab. A repo's node says where the repo is on your machine
// as the pointer rests on it, and its ⋯ copies that path, shows it in the file manager, and opens the Workspace too.
func TestTheWorkspaceFromTheNavigator(t *testing.T) {
	s, _, se := apptest.SandboxedScene(t, imageBackend{log: filepath.Join(t.TempDir(), "build.log")})
	s.Run("navigator.form.set", registry.Args{"form": "wide"})
	p, ok := se.Primary()
	if !ok {
		t.Fatal("the session has no repo")
	}
	where := kit.TildePath(p.Dir)
	s.Frame()

	s.UI().Pointer(render.PointerEvent{Kind: render.PointerMove, Pos: apptest.Centre(s.Within("Navigator", p.Name).Bounds)})
	s.Frame()
	s.SetNow(s.Now().Add(time.Second))
	s.Frame()
	if !s.Has(where) {
		t.Errorf("resting on %s's node doesn't say it's at %s:\n%s", p.Name, where, s.Text())
	}

	pick := func(item string) {
		t.Helper()
		s.ClickOn(p.Name + "'s tools")
		s.Until(item+" in the ⋯", func() bool { return s.FindRole(render.RoleMenuItem, item) != nil })
		s.Click(apptest.Centre(s.FindRole(render.RoleMenuItem, item).Bounds), 0)
		s.Frame()
	}
	pick("Copy path")
	if s.Desktop.Text != p.Dir {
		t.Errorf("Copy path copied %q, not %s", s.Desktop.Text, p.Dir)
	}
	reveal := "Reveal in file manager"
	if runtime.GOOS == "darwin" {
		reveal = "Reveal in Finder"
	}
	pick(reveal)
	if !slices.Contains(s.Desktop.Shown, p.Dir) {
		t.Errorf("%s showed %v, not %s", reveal, s.Desktop.Shown, p.Dir)
	}

	pick("Workspace")
	s.Until("the Workspace, from the repo's ⋯", func() bool { return s.Has("DIRECTORIES", where) })
	s.Run("view.close", registry.Args{"id": kit.WorkspaceView})
	s.Until("the Workspace closed", func() bool { return !s.Has("DIRECTORIES") })
	s.Click(apptest.Centre(s.Within("Tools", "Workspace").Bounds), 0)
	s.Until("the Workspace, from the navigator's head", func() bool { return s.Has("DIRECTORIES", where) })
}
