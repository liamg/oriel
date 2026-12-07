---
id: shell/navigate
covers: [nav.back, nav.forward]
related: [shell/tabs, shell/help]
---

# Back and forward

Oriel remembers where you've been, like an IDE or a browser: each session you brought to the front, each full page
you opened over it (Stats, Jobs, Settings…), each view you put in front of the main area (a file's tab, the diff,
Ship…) and each jump you made in one. Back puts the one before up again, forward undoes it. Going somewhere new after
going back drops what was forward. A session archived since, or a view closed since, is passed over.

- **In the editor**, a jump is what `⌃o` would come back from: go to definition, `G`, a search, another file opened in
  the window. Moving the cursor otherwise doesn't add a stop; back returns to where you left it.
- **In the diff**, each file you select and each jump to a line (a thread, `]t`) is a stop.
- **In help**, back and forward go through the pages you've read.
- Focusing a view in a dock (the terminal, the Explorer, the agent console) isn't a stop.

The mouse's side buttons are back and forward: the keys `<X1Mouse>` (back) and `<X2Mouse>` (forward), Vim's names
for them, so you can map them like any key. On Linux they work under Wayland, not yet under X11.

{{keys "nav.*"}}
