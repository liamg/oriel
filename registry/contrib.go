package registry

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
)

// Contribution is anything a feature registers for another to use, by kind and name: an agent tool, a prompt pack,
// a session kind, a HUD indicator, a status rule. A later one of a kind and name shadows the earlier until disposed.
type Contribution interface {
	ContributionKind() string
	ContributionName() string
}

// ContributionsOf are the contributions of T's kind (its ContributionKind), as Ts: the kind comes from the type, so
// it can't be mistyped, and one of another type registered under the kind is left out rather than cast.
func ContributionsOf[T Contribution](r Contributions) []T {
	var zero T
	var out []T
	for _, c := range r.Contributions(zero.ContributionKind()) {
		if t, ok := c.(T); ok {
			out = append(out, t)
		}
	}
	return out
}

func (r *reg) Contribute(c Contribution) Disposable {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := c.ContributionKind() + "\x00" + c.ContributionName()
	tok := r.contribs.push(k, c, r.tokens.Add(1))
	r.contribBy = nil
	r.contribGen++
	return DisposeFunc(func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.contribs.remove(k, tok)
		r.contribBy = nil
		r.contribGen++
	})
}

func (r *reg) Contribution(kind, name string) (Contribution, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.contribs.top(kind + "\x00" + name)
}

// Sourced is a contribution that says who registered it, for the faults it causes.
type Sourced interface{ ContributionSource() string }

// SourceOf is who registered c: its ContributionSource, else its Source field; "" when it has neither.
func SourceOf(c Contribution) string {
	if s, ok := c.(Sourced); ok {
		return s.ContributionSource()
	}
	if f, ok := sourceField(reflect.ValueOf(c)); ok {
		return f.String()
	}
	return ""
}

// WithSourceOf is c with src for its Source field when it has one left empty.
func WithSourceOf(c Contribution, src string) Contribution {
	v := reflect.ValueOf(c)
	if f, ok := sourceField(v); !ok || f.String() != "" {
		return c
	}
	cp := reflect.New(v.Type()).Elem()
	cp.Set(v)
	cp.FieldByName("Source").SetString(src)
	out, _ := cp.Interface().(Contribution)
	return out
}

// sourceField is a struct's string Source field.
func sourceField(v reflect.Value) (reflect.Value, bool) {
	if v.Kind() != reflect.Struct {
		return reflect.Value{}, false
	}
	f := v.FieldByName("Source")
	return f, f.IsValid() && f.Kind() == reflect.String
}

func (r *reg) ContributionsGen() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.contribGen
}

func (r *reg) ContributionKinds() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for k := range r.contribs {
		if kind, _, ok := strings.Cut(k, "\x00"); ok && !slices.Contains(out, kind) {
			out = append(out, kind)
		}
	}
	slices.Sort(out)
	return out
}

func (r *reg) Contributions(kind string) []Contribution {
	r.mu.Lock()
	defer r.mu.Unlock()
	if out, ok := r.contribBy[kind]; ok {
		return out[:len(out):len(out)]
	}
	var out []Contribution
	for k := range r.contribs {
		if strings.HasPrefix(k, kind+"\x00") {
			c, _ := r.contribs.top(k)
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b Contribution) int { return strings.Compare(a.ContributionName(), b.ContributionName()) })
	if r.contribBy == nil {
		r.contribBy = map[string][]Contribution{}
	}
	r.contribBy[kind] = out
	return out[:len(out):len(out)]
}

// AgentTool is a tool offered to agents beside Oriel's own: an LSP lookup, a plugin's query, the
// assistant's sessions. The agent sees it as mcp__oriel__<Name>. Run runs in the app; SessionOf(ctx) is the session
// that asked, AgentOf(ctx) the agent. Run may return an Acted to say what it did and how to take it back.
type AgentTool struct {
	Name, Desc string
	Params     map[string]string // name → type: "string", "number?"; or InputSchema
	// InputSchema is the input's JSON Schema, when Params can't say it: lists, enums.
	InputSchema json.RawMessage
	ReadOnly    bool // changes nothing: allowed without asking
	// For are the agents it's offered to: session kinds ("work") or utility agents ("assistant"). None is every
	// session's agent and no utility agent.
	For []string
	// Reads names the data it reads ("github", "linear"), which the assistant lists as its sources.
	Reads string
	// Confirm makes it an act that waits for the user's yes: what it will do, shown by the agent's owner before Run.
	// It returns ErrGranted when this call needs no yes, and an error to refuse it.
	Confirm func(ctx Ctx, params Args) (Confirmation, error)
	Run     func(ctx Ctx, params Args) (any, error)
	// Adds makes it a part of another tool's answer rather than a tool of its own: when the tool named Adds is
	// called, the answer is each one's result under its Reads (or Name): agentbus's review requests beside GitHub's.
	Adds string
	// CoveredBy are MCP servers that already do what it does, by name or part of where they run (mcp.linear.app): an
	// agent that reaches one of its own, or through its sandbox's gateway, isn't offered it. "oriel-gw" is the gateway
	// itself, for what a sandbox's agent does through it instead.
	CoveredBy []string
	Source    string
}

// PromptPack is a named prompt and the tools that go with it.
type PromptPack struct {
	Name, Prompt string
	Tools        []string
	Source       string
}

// GatewayTool is a tool a sandboxed session's agent calls through Oriel's gateway (oriel__ and Name), run on this
// machine with the user's credentials. The gateway's rules decide each call as they do its own tools': asked by
// default, and when ReadOnly allowed unless a rule says otherwise. Its schema's project argument names the project
// the call is about, in a workspace with more than one.
type GatewayTool struct {
	Name, Desc  string
	InputSchema json.RawMessage
	ReadOnly    bool
	// Run answers a call; an error is the agent's to read.
	Run    func(ctx context.Context, c GatewayCall) (string, error)
	Source string
}

// GatewayCall is a call of a GatewayTool: its arguments, and the project it's about.
type GatewayCall struct {
	Session string
	Project string
	Dir     string   // the project's checkout on this machine
	Env     []string // the sandbox's git guard, for git or a host CLI run in Dir
	Args    json.RawMessage
}

// StatusRule picks a session's status colour from its fields, or "" to leave it.
type StatusRule struct {
	Name   string
	Rule   func(session map[string]any) (string, error)
	Source string
}

func (GatewayTool) ContributionKind() string   { return "gateway.tool" }
func (t GatewayTool) ContributionName() string { return t.Name }
func (AgentTool) ContributionKind() string     { return "agent.tool" }
func (t AgentTool) ContributionName() string   { return t.Name }
func (PromptPack) ContributionKind() string    { return "agent.pack" }
func (p PromptPack) ContributionName() string  { return p.Name }
func (StatusRule) ContributionKind() string    { return "status.rule" }
func (s StatusRule) ContributionName() string  { return s.Name }

// InspectSection is part of :Inspect: rows about what's under the cursor, shown in
// Order. The editor gives its syntax and decorations; anything else can add its own.
type InspectSection struct {
	Name   string // "TREE-SITTER"
	Order  int
	Rows   func() []InspectRow
	Source string
}

// InspectRow is one line of a section: what, about it, and where it comes from.
type InspectRow struct {
	Key, Value, Source string
	Faded              bool // shadowed, or not here yet
}

func (InspectSection) ContributionKind() string   { return "inspect.section" }
func (s InspectSection) ContributionName() string { return s.Name }

// Font is a font file a plugin ships ([contributes] fonts), by its file name.
type Font struct {
	Name, Path, Source string
}

// Icon is an icon file a plugin ships ([contributes] icons), named by its file name without the
// extension.
type Icon struct {
	Name, Path, Source string
	Data               []byte // the file's contents in place of Path: a bundled plugin's
}

func (Font) ContributionKind() string   { return "font" }
func (f Font) ContributionName() string { return f.Name }
func (Icon) ContributionKind() string   { return "icon" }
func (i Icon) ContributionName() string { return i.Name }
