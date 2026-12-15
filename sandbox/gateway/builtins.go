package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/liamg/oriel/sandbox/mcp"
)

// Prefix starts the name of each of Oriel's own tools.
const Prefix = "oriel__"

// toolResult turns the outcome of a host action into a tool result.
func toolResult(err error, ok string) mcp.CallResult {
	if err != nil {
		return mcp.TextResult(err.Error(), true)
	}
	return mcp.TextResult(ok, false)
}

// decodeArgs reads a tool call's arguments into in: none at all are the defaults, and ones that don't fit refuse
// the call rather than run it on empty values.
func decodeArgs(args json.RawMessage, in any) error {
	if len(bytes.TrimSpace(args)) == 0 {
		return nil
	}
	if err := json.Unmarshal(args, in); err != nil {
		return fmt.Errorf("the tool's arguments: %w", err)
	}
	return nil
}

type projectArg struct {
	Project string `json:"project"`
}

func schema(props map[string]any, required ...string) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"type": "object", "properties": props, "required": append([]string{}, required...)})
	return b
}

var (
	strProp     = map[string]any{"type": "string"}
	projectProp = map[string]any{"type": "string", "description": "The project, in a workspace with more than one"}
)

// Builtins are Oriel's own host actions, run by h with the host's credentials.
func Builtins(h Host) map[string]Builtin {
	b := map[string]Builtin{}
	add := func(name, desc string, sch json.RawMessage, alwaysAsk bool, run func(context.Context, json.RawMessage) (mcp.CallResult, error)) {
		full := Prefix + name
		b[full] = Builtin{Tool: mcp.Tool{Name: full, Description: desc, InputSchema: sch}, AlwaysAsk: alwaysAsk, Run: run}
	}
	// looks marks a builtin as only looking: it's allowed unless a rule says otherwise.
	looks := func(name string) {
		t, ro := b[Prefix+name], true
		t.Tool.Annotations = &mcp.ToolAnnotations{ReadOnlyHint: &ro}
		b[Prefix+name] = t
	}
	sync := func(run func(context.Context, string) error, done string) func(context.Context, json.RawMessage) (mcp.CallResult, error) {
		return func(ctx context.Context, args json.RawMessage) (mcp.CallResult, error) {
			var in projectArg
			if err := decodeArgs(args, &in); err != nil {
				return toolResult(err, ""), nil
			}
			return toolResult(run(ctx, in.Project), done), nil
		}
	}

	add("commit", "Commit changes in a project on the host, with the user's git identity and signing. files defaults to every changed file.",
		schema(map[string]any{"message": strProp, "files": map[string]any{"type": "array", "items": strProp}, "project": projectProp}, "message"), false,
		commitRun(h))
	add("push", "Push this workspace's branch to its push remote (origin, or a fork set by remote.pushDefault), from the host. force: after a rebase or amend, replace the remote's branch, with a lease (--force-with-lease --force-if-includes). When git signs commits, a branch with an unsigned commit isn't pushed.",
		schema(map[string]any{"project": projectProp, "force": map[string]any{"type": "boolean"}}), false,
		pushRun(h))
	add("pull", "Pull the branch from its push remote, fast-forward only, on the host.", schema(map[string]any{"project": projectProp}), false,
		sync(h.Pull, "Pulled."))
	add("fetch", "Fetch origin, and the branch's push remote when it's a fork, on the host.", schema(map[string]any{"project": projectProp}), false,
		sync(h.Fetch, "Fetched."))
	add("repos", "List the user's repositories that could join this workspace, by name and host path. The sandbox cannot see them itself; pass a path to oriel__add_project.",
		schema(map[string]any{}), false,
		reposRun(h))
	add("add_project", "Bring another of the user's repositories into this workspace. The agent restarts, resumed, once its turn ends, to see it.",
		schema(map[string]any{"repo": map[string]any{"type": "string", "description": "Path of the repository on the host, as oriel__repos lists it"}}, "repo"), false,
		addProjectRun(h))
	add("ask_user_to_run", "Ask the user to let Oriel run a command on their machine that the sandbox cannot (docker, tilt, anything needing the host), once. cwd is the workspace root by default, a path relative to it, or an absolute host path. Blocks until they answer; returns the command's output, or their note if they refuse. Never use it to install dependencies: that runs the repo's own scripts on the host; use oriel__ssh_agent and install in the sandbox.",
		schema(map[string]any{"command": strProp, "why": strProp, "cwd": strProp}, "command", "why"), true,
		func(ctx context.Context, args json.RawMessage) (mcp.CallResult, error) {
			var in struct {
				Command string `json:"command"`
				Cwd     string `json:"cwd"`
			}
			if err := decodeArgs(args, &in); err != nil {
				return toolResult(err, ""), nil
			}
			return h.RunOnHost(ctx, in.Command, in.Cwd), nil
		})
	add("ssh_agent", "Let the sandbox use the user's ssh-agent for a few minutes (at most 5): for cloning or installing dependencies from private repositories over ssh. The keys stay on the host; each use may need the user's security-key touch.",
		schema(map[string]any{"why": strProp, "minutes": map[string]any{"type": "integer", "minimum": 1, "maximum": 5}}, "why"), false,
		sshAgentRun(h))
	for _, name := range []string{"fetch", "repos"} {
		looks(name)
	}
	b[Prefix+"request_host"] = Builtin{
		Tool: mcp.Tool{Name: Prefix + "request_host", InputSchema: schema(map[string]any{"why": strProp}, "why"),
			Description: "Ask the user to run this session outside the sandbox, with their full access. Only for a task that cannot be done in the sandbox at all; say exactly why. A refusal holds for the rest of the session."},
		Direct: true,
		Run: func(ctx context.Context, args json.RawMessage) (mcp.CallResult, error) {
			var in struct {
				Why string `json:"why"`
			}
			if err := decodeArgs(args, &in); err != nil {
				return toolResult(err, ""), nil
			}
			ok, msg := h.RequestHost(ctx, in.Why)
			return mcp.TextResult(msg, !ok), nil
		},
	}
	return b
}

// pushRun pushes, for oriel__push.
func pushRun(h Host) func(context.Context, json.RawMessage) (mcp.CallResult, error) {
	return func(ctx context.Context, args json.RawMessage) (mcp.CallResult, error) {
		var in struct {
			Project string `json:"project"`
			Force   bool   `json:"force"`
		}
		if err := decodeArgs(args, &in); err != nil {
			return toolResult(err, ""), nil
		}
		return toolResult(h.Push(ctx, in.Project, in.Force), "Pushed."), nil
	}
}

// commitRun commits, for oriel__commit.
func commitRun(h Host) func(context.Context, json.RawMessage) (mcp.CallResult, error) {
	return func(ctx context.Context, args json.RawMessage) (mcp.CallResult, error) {
		var in struct {
			Message string   `json:"message"`
			Files   []string `json:"files"`
			Project string   `json:"project"`
		}
		if err := decodeArgs(args, &in); err != nil {
			return toolResult(err, ""), nil
		}
		n, err := h.Commit(ctx, in.Project, in.Message, in.Files)
		return toolResult(err, fmt.Sprintf("Committed %d file(s).", n)), nil
	}
}

// reposRun lists the repositories that could join, for oriel__repos.
func reposRun(h Host) func(context.Context, json.RawMessage) (mcp.CallResult, error) {
	return func(ctx context.Context, _ json.RawMessage) (mcp.CallResult, error) {
		repos, err := h.Repos(ctx)
		if err != nil {
			return toolResult(err, ""), nil
		}
		if len(repos) == 0 {
			return mcp.TextResult("No repositories available to add: none found under the repository roots in Oriel's settings.", false), nil
		}
		var sb strings.Builder
		for _, r := range repos {
			fmt.Fprintf(&sb, "%s\t%s\n", r.Name, r.Path)
		}
		return mcp.TextResult(sb.String(), false), nil
	}
}

// addProjectRun adds a project, for oriel__add_project.
func addProjectRun(h Host) func(context.Context, json.RawMessage) (mcp.CallResult, error) {
	return func(ctx context.Context, args json.RawMessage) (mcp.CallResult, error) {
		var in struct {
			Repo string `json:"repo"`
		}
		if err := decodeArgs(args, &in); err != nil {
			return toolResult(err, ""), nil
		}
		a, err := h.AddProject(ctx, in.Repo)
		if err != nil {
			return mcp.TextResult(err.Error(), true), nil
		}
		return mcp.TextResult(addedText(a), false), nil
	}
}

// sshAgentRun lends the ssh-agent, for oriel__ssh_agent.
func sshAgentRun(h Host) func(context.Context, json.RawMessage) (mcp.CallResult, error) {
	return func(ctx context.Context, args json.RawMessage) (mcp.CallResult, error) {
		var in struct {
			Minutes int `json:"minutes"`
		}
		if err := decodeArgs(args, &in); err != nil {
			return toolResult(err, ""), nil
		}
		until, err := h.SSHAgent(ctx, time.Duration(in.Minutes)*time.Minute)
		if err != nil {
			return mcp.TextResult(err.Error(), true), nil
		}
		return mcp.TextResult(fmt.Sprintf("The ssh-agent is available until %s, at $SSH_AUTH_SOCK. Run what needs it now; after that it is closed again.",
			until.Format("15:04:05")), false), nil
	}
}

// addedText is add_project's answer. The sandbox the agent is in cannot see
// the project or its toolchains, so it says so plainly: nothing more can be
// done here before the restart.
func addedText(a Added) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Added %s at %s.", a.Name, a.Dir)
	switch {
	case a.ToolsErr != nil:
		fmt.Fprintf(&sb, " Its toolchains did not install: %v. The restart tries again.", a.ToolsErr)
	case len(a.Tools) > 0:
		fmt.Fprintf(&sb, " Installed %s.", strings.Join(a.Tools, ", "))
	}
	sb.WriteString(" This sandbox has neither the project nor its toolchains. Run nothing else: end your turn now. You restart, with this conversation, in a sandbox that has both.")
	return sb.String()
}
