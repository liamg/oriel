---
id: files/diff
covers: [diff]
related: [files/explorer, files/commit, agent/requests]
---

# Diff

The review surface: a repo's branch against its base (the merge-base with origin's default branch, or main), your
uncommitted work included. The Explorer's Changed scope and the agent console's **view in diff** open it
(`diff.open`, with the work tree's `root` and a `file` in it). From Uncommitted (`explorer.diff.open`, or `diff.open` with `against` `head`), a
file's diff is against the last commit instead: what isn't committed, in a tab of its own (**Uncommitted · repo**),
each file once, staged and unstaged changes together. Opened at a line (a review's **Jump to code**, a finding's place), it
selects that line, removed or added, in the middle of the view.

## Files {#files}

The diff is every file the branch changes; the Explorer's Changed scope lists them, and a click on one there
expands it here and scrolls it to the top. Each file has a header with its path and size, and how many of its hunks
are reviewed. A click on the header shows or folds it. Only the first file opens expanded, or every file with
`diff.expanded` on; **Expand all** at the top of the diff, or `zA` (`diff.expand` with `all`), shows every file; with every one shown,
**Fold all** (or `zA` again) folds them. Plugins can add a column of their own boxes at the left.

## Hunks {#hunks}

Each hunk starts with git's `@@` line and the function, method or type it's in. Removed lines are red and added
ones green, the words that changed in a changed line marked brighter. A click selects a line: it's filled and edged
A click on a line selects it and starts a comment on it: a thread opens between the lines, its composer saying who
it's for (in a review, the author or the agent; otherwise the agent). On a removed line, or a range of only removed
lines, the thread is on the old file's lines, as GitHub's left side is, and shows under them. The selected line is filled and edged in the
accent, and the foot of the diff says where it is and the keys that act on it (`gc` comment, `ga` ask the agent,
`o` open it in the editor, `?` explain). A right-click selects it too, with a menu: **Open in file** (the whole
file in the editor, at that line), **Comment…**, **Ask the agent…**, **Explain** and **Copy reference** (`path:line`).

## Unchanged lines {#context}

A hunk shows three unchanged lines either side of its change; the rest are hidden behind a row saying how many. Its
arrows show them as GitHub's do, 20 lines a click: **↑** above the first hunk shows lines up from it, **↓** below the
last shows lines down to the file's end, and between two hunks **↓** shows lines down from the hunk above and **↑**
lines up from the one below, until 20 or fewer are left, which **↕** shows at once. `zo` shows 20 lines each side
of the selected hunk, `zR` every hidden line of the file (`diff.context.expand`). The lines stay shown until the
file's change does. Threads on them show under them, but comments are made on the diff's own lines.

## Threads not on its lines {#off}

An open thread the diff can't show between its lines (a review's finding on code since deleted, on a line with no
changes now, or on a file the change no longer touches) is listed above the files, at the line it's on or was on,
saying why. A click opens it.

## Threads not on its lines {#off}

An open thread the diff can't show between its lines is listed above the files, at the line it's on or was on,
saying why: the code it was on is gone (deleted since a review's finding was made on it), its line has no changes
now, or its file has none. Where the code is gone, the line it was on is quoted under it, and opened, the thread
shows that code as it was. A click opens it.

## Long lines {#wrap}

**wrap** in a file's header (or `diff.wrap.toggle`) wraps long lines onto the rows below, or stops; it's the editor's
`editor.wrap`, so the editor's `:set wrap` and its status line's **wrap** switch it too. Not wrapped, a file's
lines scroll across together, the line numbers staying put: with a sideways wheel or trackpad, ⇧ and the wheel, or
`zl`/`zh` (a column) and `zL`/`zH` (half the view).

## Split or unified {#layout}

**split** shows the old file at the left and the new at the right; **unified** shows one above the other. Until you
pick one, a diff is split with room and unified in a narrow pane (Changes beside a conversation, say); the choice is
remembered (`diff.layout`). In split, drag a hunk's header where the old and new sides meet to give one side more
room; a double click there shares the line evenly again. The diff forgets the drag when it's rebuilt.

## The side column {#side}

Plugins put views across the diff's top (a review's brief), in its header (a review's reading) and in columns at its
right, such as a second opinion's findings; and they can order its files (`oriel.diff.order`), as a review lists them
in reading order. **›** shrinks the column to a strip along the edge that reads its views' names, and a click on the
strip opens it again; in a diff too narrow for it beside the change (Changes beside a conversation), it starts
shrunk. Drag its left edge to make it wider or narrower, up to half the diff; a double click puts it back.

## Changes {#changes}

In a work session the diff is **Changes**, beside the conversation: the session's whole change, against its base
branch.

## Reviewed {#review}

**Mark reviewed** at a hunk's right, or `r`, marks it reviewed; `R` marks the whole file and moves on to the next
(`diff.file.review`). A mark belongs to the change itself, not to its place, so it stays when other parts of the file
are edited, and it's kept with the session. A file is reviewed once every one of its hunks is marked; one with no lines
to mark (a rename, a binary, an empty file) is marked whole by `R`, and one whose diff is still being read is marked
once it's in.

## Explain {#explain}

The `?` at a hunk's left, or `?` on a selected line, asks for the code there to be explained.

## Keys {#keys}

`]h` and `[h` go between hunks, `]f` and `[f` between files, `]t` and `[t` between the threads on its lines, `j`
and `k` between lines, `r` marks the hunk reviewed, `R` the file (and moves on), `gc` opens a thread on the
line (or the hunk's lines), `?` explains, `o` opens the line in the editor, `⏎` shows or folds the file, `zA` every file, `zo` and
`zR` show hidden lines, and `zl`, `zh`, `zL` and `zH` scroll across. A click on a line opens a thread on it too
(see [Between the lines](agent/requests#inline)), and a Shift-click on another line of its hunk widens that thread to
the lines between, keeping what you've written.

`Space h d` (`diff.file.toggle`) switches between a file and its diff. From the editor, it opens the diff with that
file expanded at the cursor's line; from the diff, it goes back to the file in the editor at the selected line.

{{keys "diff.*"}}

## Images {#images}

A changed image is drawn rather than listed as binary: **Side by side**, the old version beside the new with each
one's dimensions and size, or **Slider**, the two overlaid with a divider you drag (or move with `h`/`l`): the old
left of it, the new right. An added or deleted image shows its one side. Click an image, or ⤢ on the slider, to see
the two large in the lightbox.
