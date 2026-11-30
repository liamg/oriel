local L = oriel

local count = 0
local proc = L.process.spawn("bin/oriel-hello", {})

local function greeting()
  return L.option["plugin.hello.greeting"] or "hello"
end

L.option{ name = "plugin.hello.greeting", type = "string", default = "hello", help = "What it says",
  on_change = function() L.hud.refresh("hello") end }

local function more()
  count = count + 1
  L.hud.refresh("hello")
end

L.command("hello.count", more)

L.hud.indicator("hello", function()
  return L.ui.row{
    L.ui.button{ id = "more", label = "More", on_click = more },
    L.ui.text(greeting() .. " · " .. count),
    L.ui.text(os.date("!%H:%M:%S", math.floor(L.now()))),
    gap = 8,
  }
end, { slot = "inbox.foot", every = "1s" })

-- hello.bar is a title-bar indicator that's a button.
local clicked = false
L.hud.indicator("hello.bar", function()
  return L.ui.indicator{ id = "hello.bar", label = "HELLO", value = clicked and "clicked" or "", dot = "ok",
    on_click = function()
      clicked = true
      L.hud.refresh("hello.bar")
    end }
end, { slot = "title-bar.right" })

L.hud.indicator("hello.say", function()
  local draft = L.ui.state("hello.say", { text = "" })
  return L.ui.input{ id = "say", value = draft.text, placeholder = "say something…", label = "Greeting",
    on_change = function(t)
      draft.text = t
      L.hud.refresh("hello.say")
    end,
    on_submit = function(t) L.option["plugin.hello.greeting"] = t end }
end, { slot = "hud", title = "HELLO" })

-- hello.pick autocompletes from a list: a pick calls on_pick.
L.hud.indicator("hello.pick", function()
  local f = L.ui.state("hello.pick", { text = "", picked = "" })
  return L.ui.column{
    L.ui.input{ id = "pick", value = f.text, placeholder = "pick someone…", label = "Someone",
      suggestions = { "tom@x.io", { value = "priya@x.io", detail = "active" } },
      on_change = function(t)
        f.text = t
        L.hud.refresh("hello.pick")
      end,
      on_pick = function(v)
        f.text, f.picked = v, v
        L.hud.refresh("hello.pick")
      end },
    L.ui.text(f.picked ~= "" and ("picked " .. f.picked) or "picked nobody"),
    gap = 4,
  }
end, { slot = "hud", title = "PICK" })

L.agent.tool{ name = "greet", ["for"] = { "assistant" }, read_only = true, async = true, desc = "Greet someone.",
  params = { who = "string" },
  run = function(p, done)
    proc:request("echo", { text = greeting() .. ", " .. p.who }, function(res, err)
      if err then
        return done(nil, tostring(err))
      end
      done({ said = res.text, count = count })
    end)
  end }

-- wave is an act, answered at once: its confirm and its run both get the call's arguments.
L.agent.tool{ name = "wave", ["for"] = { "assistant" }, desc = "Wave at someone.", params = { who = "string" },
  confirm = function(p) return { title = "Wave", lead = "Wave at " .. p.who } end,
  run = function(p) return { result = { waved = p.who }, line = "waved at " .. p.who } end }
