package assistant

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/theme"
	"github.com/liamg/oriel/ui"
	"github.com/liamg/oriel/ui/widget"
)

// Slash commands: what's typed in Ori's composer as /name runs here, never reaching its agent. Anything else that
// starts with / is a message.

type slashCommand struct {
	name, args, desc string
	run              func(x *Assistant, arg string) error
}

var errNoThread = errors.New("no thread is open")

func slashCommands() []slashCommand {
	return []slashCommand{
		{"new", "", "Start a new thread", func(x *Assistant, _ string) error {
			return x.h.Run(context.Background(), "assistant.new", nil)
		}},
		{"exit", "", "End this thread and put Ori away", func(x *Assistant, _ string) error {
			if err := x.h.Run(context.Background(), "assistant.new", nil); err != nil {
				return err
			}
			x.setOpen(false)
			return nil
		}},
		{"rename", "name", "Rename this thread", func(x *Assistant, arg string) error {
			tp := x.topic(x.topics.open)
			switch {
			case tp == nil:
				return errNoThread
			case arg == "":
				return errors.New("/rename needs a name")
			}
			tp.Name = clipMiddle(arg, topicName)
			x.saveTopics()
			return nil
		}},
		{"delete", "", "Delete this thread", func(x *Assistant, _ string) error {
			if x.topic(x.topics.open) == nil {
				return errNoThread
			}
			x.deleteTopic(x.topics.open)
			return nil
		}},
		{"quiet", "minutes|off", "Say nothing by yourself for a while (an hour if no minutes)", func(x *Assistant, arg string) error {
			if arg == "off" {
				x.setQuiet(time.Time{})
				return nil
			}
			n := 60
			if arg != "" {
				v, err := strconv.Atoi(arg)
				if err != nil || v <= 0 {
					return errors.New("/quiet takes minutes, or off")
				}
				n = v
			}
			x.setQuiet(x.h.Clock().Now().Add(time.Duration(n) * time.Minute))
			return nil
		}},
		{"unread", "", "Open the thread of the next thing waiting", func(x *Assistant, _ string) error {
			if len(x.bubbles.queue) == 0 {
				return errors.New("nothing's waiting")
			}
			x.openTopic(x.bubbles.queue[0].topic)
			return nil
		}},
		{"clear", "", "Mark everything waiting read", func(x *Assistant, _ string) error {
			x.readAll()
			return nil
		}},
		{"help", "", "List these", func(x *Assistant, _ string) error {
			x.draft = "/"
			return nil
		}},
	}
}

// slash runs text as a slash command, saying whether it was one.
func (x *Assistant) slash(text string) bool {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "/") {
		return false
	}
	name, arg, _ := strings.Cut(text[1:], " ")
	i := slices.IndexFunc(slashCommands(), func(sc slashCommand) bool { return sc.name == name })
	if i < 0 {
		return false
	}
	x.draft = ""
	x.report(slashCommands()[i].run(x, strings.TrimSpace(arg)))
	return true
}

// slashMenu lists the commands that match what's typed while it's a / and a name: a click fills one in, or runs one
// that takes nothing.
func (x *Assistant) slashMenu(c *ui.Ctx) {
	typed, ok := strings.CutPrefix(x.draft, "/")
	if !ok || strings.Contains(typed, " ") {
		return
	}
	th := c.Theme()
	var match []slashCommand
	for _, sc := range slashCommands() {
		if strings.HasPrefix(sc.name, typed) {
			match = append(match, sc)
		}
	}
	if len(match) == 0 {
		return
	}
	c.Column("slash", ui.Style{W: ui.Flex(1), Gap: 1, Role: ui.RoleList, Label: "Commands"}, func(c *ui.Ctx) {
		for _, sc := range match {
			in := widget.Clickable(c, sc.name, ui.Style{W: ui.Flex(1), Pad: ui.PadXY(10, 4), Gap: 10, Radius: 6, Label: "/" + sc.name,
				Tooltip: sc.desc, Help: assistantHelp + "#commands"}, func(c *ui.Ctx) {
				name := "/" + sc.name
				if sc.args != "" {
					name += " " + sc.args
				}
				c.Text("n", name, widget.MonoFont(11.5, th.C(theme.Fg)))
				c.Text("d", sc.desc, widget.UIFont(12, th.C(theme.FgMuted)))
			})
			if in.Clicked {
				if sc.args == "" {
					x.slash("/" + sc.name)
				} else {
					x.draft = "/" + sc.name + " "
				}
				x.focus = true
			}
		}
	})
}

// deletedTopic is what a deleted thread's entries, and dividers, are filed under: shown nowhere.
const deletedTopic = "-"

// deleteTopic takes a thread out of Ori's history, with what waits from it; open, Ori starts afresh.
func (x *Assistant) deleteTopic(id string) {
	t := &x.topics
	t.List = slices.DeleteFunc(t.List, func(tp *topic) bool { return tp.ID == id })
	for seq, of := range t.of {
		if of == id {
			t.of[seq] = deletedTopic
		}
	}
	x.readBubble(id)
	if t.sayIn == id {
		t.sayIn = ""
	}
	x.saveTopics()
	if t.open == id {
		kit.RunOrNotify(x.h, "assistant", "assistant.new", nil)
	}
}
