package app_test

import (
	"strings"
	"testing"

	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/registry"
)

// chatPlugin draws a chat window with oriel.ui's scroll, wrapped text, markdown and tooltips, and a title-bar
// icon_button lit while it's open.
const chatPlugin = `local L = oriel
local said = {
  { who = "bob", email = "bob@x.io", text = "Has anyone looked at the **pricing** rounding? Negative values round the wrong way, see [the issue](https://example.com/issues/12)." },
  { who = "priya", email = "priya@x.io", text = "On it.\nI'll push a fix to ` + "`roundHalfEven`" + ` after lunch." },
}

L.view.override("chat", function()
  local log = { id = "log", follow = true, gap = 10, pad = 12 }
  for _, m in ipairs(said) do
    log[#log + 1] = L.ui.column{
      L.ui.text(m.who, "accent", { tooltip = m.email }),
      L.ui.markdown(m.text, { breaks = true, id = "m" .. #log }),
      gap = 2,
    }
  end
  log[#log + 1] = L.ui.text("A long note that wraps to the window's width rather than running past its edge, in the UI's face.", "dim", { wrap = true, select = true })
  return L.ui.column{ L.ui.scroll(log) }
end)

L.view.override("title-bar.right.30-chat", function()
  return L.ui.icon_button{ id = "chat", icon = "chat", label = "Chat", badge = 2, active = L.view.shown("chat"),
    on_click = function() L.run("view.toggle", { id = "chat", place = "float", title = "Chat" }) end }
end)
`

// The chat plugin's window floats with its messages wrapped and its markdown drawn, and its title-bar button is lit
// with its count.
func TestPluginNodes(t *testing.T) {
	s := apptest.New(t, apptest.Options{WorkDir: t.TempDir()})
	s.WriteConfig(map[string]string{"init.lua": chatPlugin})
	s.ReloadLua()
	if x := lua(s); x.Err() != nil {
		t.Fatal(x.Err())
	}
	s.Run("view.open", registry.Args{"id": "chat", "place": "float", "title": "Chat"})
	s.Frame()
	s.Frame()
	for _, want := range []string{"bob", "pricing", "roundHalfEven", "the issue"} {
		if !strings.Contains(s.Text(), want) {
			t.Errorf("the window lacks %q:\n%s", want, s.Text())
		}
	}
	if b := s.Node("Chat"); b == nil || !b.Selected {
		t.Errorf("the title-bar button isn't lit with its window open: %+v", b)
	}
	s.Golden("plugin-nodes")
}
