package tickets

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"github.com/liamg/oriel/app/kit"
	"github.com/liamg/oriel/registry"
)

// ticketTool is the ticket agent tool: a ticket in full, as its tracker has it, by key. Every session's agent has
// it, for the ticket its work, or the pull request it reviews, is for.
func (x *Tickets) ticketTool() registry.AgentTool {
	return registry.AgentTool{Name: "ticket", ReadOnly: true, Reads: "tickets", Params: map[string]string{"key": "string"}, Run: x.toolTicket,
		Desc: "Read a ticket from the user's ticket trackers (Linear…) by its key (ENG-2231): its title, state, URL, description, comments and linked pull request. Use it for the ticket a branch, commit or pull request names, to learn what the change is for."}
}

func (x *Tickets) toolTicket(ctx registry.Ctx, a registry.Args) (any, error) {
	key := strings.ToUpper(strings.TrimSpace(a.String("key")))
	if key == "" {
		return nil, fmt.Errorf("say which ticket: its key, such as ENG-2231")
	}
	tr, ok := registry.TrackerFor(x.h, key)
	if !ok {
		return nil, fmt.Errorf("no ticket tracker takes %s", key)
	}
	if x.needsKey(tr) {
		return nil, fmt.Errorf("no %s API key is set, so %s can't be read: the user sets one with :TicketKey %s", tr.Label(), key, tr.Name)
	}
	t, err := registry.LookupTicket(ctx, tr, key)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", key, err)
	}
	return ticketText(t), nil
}

// ticketText is a ticket as an agent reads it: its head, then what its tracker gave as context, else its description.
func ticketText(t registry.Ticket) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s: %s\n\n", t.Key, t.Title)
	for _, f := range [][2]string{{"Tracker", t.Tracker}, {"State", t.State}, {"Project", t.Project}, {"Priority", t.PriorityLabel}, {"URL", t.URL}} {
		if f[1] != "" {
			fmt.Fprintf(&b, "- %s: %s\n", f[0], f[1])
		}
	}
	if t.PR != nil {
		fmt.Fprintf(&b, "- Pull request: %s\n", cmp.Or(t.PR.URL, fmt.Sprintf("#%d", t.PR.Number)))
	}
	if len(t.BlockedBy) > 0 {
		fmt.Fprintf(&b, "- Blocked by: %s\n", strings.Join(t.BlockedBy, ", "))
	}
	if body := strings.TrimSpace(cmp.Or(t.Context, t.Description, t.Summary)); body != "" {
		b.WriteString("\n" + body + "\n")
	}
	return b.String()
}

// moveTool is the assistant's ticket_move: a ticket into progress, review or done, through its tracker, asking first.
func (x *Tickets) moveTool() registry.AgentTool {
	return registry.AgentTool{Name: "ticket_move", For: []string{kit.AssistantAgent}, Params: map[string]string{"key": "string", "to": "string"},
		Confirm: x.confirmMove, Run: x.toolMove,
		Desc: "Move one of the user's tickets on in its tracker (Linear…): to is started, review or done. Asks the user first."}
}

// mover is the tracker's move for to, and how it's said.
func mover(tr registry.TicketTracker, to string) (func(context.Context, string) (registry.TicketMove, error), string, error) {
	var fn func(context.Context, string) (registry.TicketMove, error)
	var word string
	switch to {
	case "started", "progress", "in progress":
		fn, word = tr.Start, "In Progress"
	case "review", "in review":
		fn, word = tr.Review, "In Review"
	case "done":
		fn, word = tr.Done, "Done"
	default:
		return nil, "", fmt.Errorf("to is started, review or done, not %q", to)
	}
	if fn == nil {
		return nil, "", fmt.Errorf("%s can't move tickets to %s", tr.Label(), word)
	}
	return fn, word, nil
}

func (x *Tickets) moveOf(a registry.Args) (registry.TicketTracker, string, string, func(context.Context, string) (registry.TicketMove, error), error) {
	key := strings.ToUpper(a.Trimmed("key"))
	tr, ok := registry.TrackerFor(x.h, key)
	if key == "" || !ok {
		return tr, key, "", nil, fmt.Errorf("no ticket tracker takes %q", key)
	}
	if x.needsKey(tr) {
		return tr, key, "", nil, fmt.Errorf("no %s API key is set: the user sets one with :TicketKey %s", tr.Label(), tr.Name)
	}
	fn, word, err := mover(tr, strings.ToLower(a.Trimmed("to")))
	return tr, key, word, fn, err
}

func (x *Tickets) confirmMove(_ registry.Ctx, a registry.Args) (registry.Confirmation, error) {
	tr, key, word, _, err := x.moveOf(a)
	if err != nil {
		return registry.Confirmation{}, err
	}
	return registry.Confirmation{Title: "Move a ticket", Lead: "The assistant wants to move this ticket in " + tr.Label() + ":",
		Rows: []registry.ConfirmRow{{Key: "ticket", Value: key}, {Key: "to", Value: word}}, Line: "move " + key + " to " + word}, nil
}

func (x *Tickets) toolMove(ctx registry.Ctx, a registry.Args) (any, error) {
	_, key, word, fn, err := x.moveOf(a)
	if err != nil {
		return nil, err
	}
	m, err := fn(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", key, err)
	}
	if !m.Moved {
		return fmt.Sprintf("%s was %s already", key, cmp.Or(m.State, word)), nil
	}
	x.h.Redraw()
	return registry.Acted{Result: key + " is " + cmp.Or(m.State, word), Line: "moved " + key + " to " + cmp.Or(m.State, word)}, nil
}
