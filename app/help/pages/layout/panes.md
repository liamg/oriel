---
id: layout/panes
covers: [app.root]
related: [editor/pane]
---

# Panes and docks

Every view lives in the layout: splits and tabs in the middle, docks along the left, right and bottom, floats,
and a drop-down.

## Tabs {#tabs}

A pane can hold several views as tabs. Click one to show it; drag it along its tab strip to reorder the tabs, or
elsewhere to move it. `⌘W` closes the tab in front, from the editor in any mode too (`⌃W c` and `q` do the same); a
session's tab along the top isn't one of these, and stays.

## Splits {#splits}

Drag the line between two panes to resize them. `⌃W =` evens them out. Each pane keeps the share its split gives it,
whatever it shows: a long line or a wide diff scrolls or is cut at the pane's edge, rather than pushing the pane beside
it.

## Side by side or tabs {#companion}

Some views come with a companion: a work session's changes beside its conversation, the code you open beside a plan's
doc. With room (a main area about 1100px wide), the companion sits beside the view in a pane of its own, and what you
open from there joins it; without, its views are tabs in the view's own pane. `⌘\` flips between the two, and the
session keeps your choice whatever the window's size. `layout.companion` pins it for every session: `beside`, `tabs`,
or `auto`.

A companion that's put away rather than closed, as a work session's Changes is, has **›** on its tab where others have
✕: it shrinks to a strip at the right of the main area, its name read down it, and a click on the strip puts it back
beside the view. Closing it by key (`⌃W c`) shrinks it the same way.

## Shrunk and popped out {#shrink}

A dock's head has **«**, **»** or **⌄** to shrink it to a strip along its edge, and **⧉** to pop its view out. A click
on the head does the same as the shrink mark: anywhere on it when the dock shows one view, beside the tabs when it
shows several (a click on a tab still brings that view to the front). Down a side, a shrunk dock's strip reads each
view's name down it, with its icon and count; along the bottom it's a line (the agent's ticker). A click on the strip
opens the dock again, so a click toggles it either way. Popped out, a view is a window, as Ori's is: drag it by its
title bar, resize it by its edges and corner, and **⤓** in its title bar docks it back where it came from. A floating pane holding one view has no tab strip: its title bar names it, and its **✕** closes it.

## Drag and drop {#drag-and-drop}

Drag a tab onto another pane's edge to split it, onto its middle or its tab strip to join its tabs, or onto a window
edge to dock it. A floating pane's tab strip, where it has one, takes the tab too.

While you drag, the target lights up and a label says what letting go does: *Split right*, *Tab with main.go*,
*Dock bottom*, *Move tab*. Joining a pane's tabs, or a dock that already has views, outlines its tab strip, shows the
new tab's slot and lights the body where its content will show. Over a tab strip, the tab goes where the pointer is,
shown by a bar between two tabs; over the body, it goes at the end. Over the rest of a floating pane the drop floats,
shown as a dashed outline.

{{keys "layout.*"}}
