local L = oriel

local s = { lines = 40, unread = 3, open = false, clicks = 0 }

-- nodes-log is a log that follows its end, with a button that adds a line.
L.view.override("nodes-log", function()
  local log = { id = "log", follow = true, gap = 2 }
  for i = 1, s.lines do
    log[#log + 1] = L.ui.text("line " .. i)
  end
  return L.ui.column{
    L.ui.scroll(log),
    L.ui.button{ id = "more", label = "More", on_click = function() s.lines = s.lines + 1 end },
  }
end)

local long = "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi rho sigma tau"
  .. " upsilon phi chi psi omega alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu"

-- nodes-text is text wrapped and not, markdown with and without breaks, tooltips, and fields narrow and grown.
L.view.override("nodes-text", function()
  return L.ui.column{
    L.ui.text(long, nil, { wrap = true, select = true }),
    L.ui.text("one line of text"),
    L.ui.markdown("# Notes\n\nSome **bold** words\nand a break", { breaks = true, id = "m1" }),
    L.ui.markdown("joined\nwith a space", { id = "m2" }),
    L.ui.markdown("```mermaid\ngraph TD\n  A-->B\n```", { id = "m3" }),
    L.ui.text("bob", "dim", { tooltip = "bob@x.io" }),
    L.ui.row{ L.ui.text("priya"), tooltip = "priya@x.io" },
    L.ui.input{ id = "narrow", label = "Narrow" },
    L.ui.input{ id = "wide", label = "Wide", grow = true },
    gap = 6,
  }
end)

-- a title-bar button with a count; a click opens its window and clears the count.
L.view.override("title-bar.right.30-nodes-chat", function()
  return L.ui.icon_button{ id = "chat", icon = "chat", label = "Chat", tooltip = "Chat with the team", badge = s.unread,
    active = s.open,
    on_click = function()
      s.open, s.unread, s.clicks = not s.open, 0, s.clicks + 1
    end }
end)

L.command("nodes.message", function() s.unread = s.unread + 1 end)

L.view.override("title-bar.right.31-nodes-shown", function()
  return L.ui.text(L.view.shown("nodes-log") and "log open" or "log closed")
end)
