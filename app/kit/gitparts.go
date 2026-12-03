package kit

import (
	"bytes"
	"cmp"
	"os"
	"time"

	"github.com/liamg/oriel/gitx"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// The git colours: a file's status letter and name, and the dots that say what's uncommitted; and a git panel's
// background.
var (
	TGitModified  = theme.Declare("git.modified", "amber")
	TGitAdded     = theme.Declare("git.added", "green")
	TGitDeleted   = theme.Declare("git.deleted", "red")
	TGitRenamed   = theme.Declare("git.renamed", "violet")
	TGitUntracked = theme.Declare("git.untracked", "fg.faint")
	TGitConflict  = theme.Declare("git.conflict", "red")
	TGitIgnored   = theme.Declare("git.ignored", "fg.ghost")
	TGitNameMod   = theme.Declare("git.name.modified", "accent")
	TGitDot       = theme.Declare("git.dot.uncommitted", "amber")
	TGitDotBoth   = theme.Declare("git.dot.both", "accent")
	TGitDotDone   = theme.Declare("git.dot.committed", "fg.faint")
	TExplorerBg   = theme.Declare("explorer.bg", "bg.surface")
)

// GitCodeTokens are the tokens a status letter is drawn in, and a file's name tinted with.
func GitCodeTokens(code byte) (letter, name theme.TokenID) {
	switch code {
	case 'M':
		return TGitModified, TGitNameMod
	case 'A':
		return TGitAdded, TGitAdded
	case 'D':
		return TGitDeleted, TGitDeleted
	case 'R', 'C':
		return TGitRenamed, TGitRenamed
	case '?':
		return TGitUntracked, TGitUntracked
	case 'U':
		return TGitConflict, TGitConflict
	}
	return 0, 0
}

// UncommittedCount is how many paths have changes not committed.
func UncommittedCount(st *gitx.State) int { return len(st.Whole()) }

// StatFresh is how long a file's size and time on disk are taken as read before they're read again.
const StatFresh = time.Second

// FileStat is a file's size and time on disk, and when they were read.
type FileStat struct {
	Size, MTime int64
	Read        time.Time
	In          bool // read at all: a clock may stand at the zero time
}

// StatNow is the file at path's stat, read at now.
func StatNow(path string, now time.Time) FileStat {
	st := FileStat{Read: now, In: true}
	if fi, err := os.Stat(path); err == nil {
		st.Size, st.MTime = fi.Size(), fi.ModTime().UnixNano()
	}
	return st
}

// IsBinary says b looks like a binary file: a NUL in its first 8000 bytes, as git decides.
func IsBinary(b []byte) bool { return bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0 }

// CommitBranch says which branch a commit goes on: "on liam/feature". On the default branch it says so, and with no
// branch (HEAD detached: branch ""), that; both are flagged.
func CommitBranch(branch, def string) (text string, flag bool) {
	switch {
	case branch == "":
		return "on no branch (detached HEAD)", true
	case branch == def:
		return "on " + branch + ", the default branch", true
	}
	return "on " + branch, false
}

// HeadIntoBase is a pull request's branches in the order code hosts name them, head merged into base:
// "liam/feature → main".
func HeadIntoBase(head, base string) string { return cmp.Or(head, "?") + " → " + cmp.Or(base, "?") }

// HeadIntoBaseLabel is HeadIntoBase read out: "Merges liam/feature into main".
func HeadIntoBaseLabel(head, base string) string {
	return "Merges " + cmp.Or(head, "?") + " into " + cmp.Or(base, "?")
}

// CommitPlace is where a commit goes, a line of its own that cuts with "…": "blog · on liam/feature", in Warn on the
// default branch or none (CommitBranch).
func CommitPlace(c *ui.Ctx, key any, repo, branch, def string, size float32) {
	th := c.Theme()
	text, flag := CommitBranch(branch, def)
	col := th.C(theme.FgFaint)
	if flag {
		col = th.C(theme.Warn)
	}
	c.Row(key, ui.Style{W: ui.Flex(1), Clip: true, Role: ui.RoleText, Label: "Commits to " + repo + " " + text}, func(c *ui.Ctx) {
		c.Text("t", repo+" · "+text, widget.MonoFont(size, col))
	})
}
