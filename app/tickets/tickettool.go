package tickets

import (
	"cmp"
	"fmt"
	"strings"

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
