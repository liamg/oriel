package plugin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/liamg/oriel/core/logs"
	"github.com/liamg/oriel/jsonrpc"
	"github.com/liamg/oriel/sandbox/ossandbox"
)

// Handler answers a plugin's request to its own host side (its Lua), before the host's methods: handled false
// passes it on to them.
type Handler func(method string, params json.RawMessage) (result any, handled bool, err error)

// SpawnOpts shape a process plugin.
type SpawnOpts struct {
	Args    []string
	Dir     string          // its working directory: the plugin's own by default
	Env     []string        // added to the environment it gets
	Request Handler         // its requests to the host
	Notify  Handler         // its notifications, the result dropped
	Exit    func(err error) // once it has stopped, with why: nil for a clean exit
	Stderr  io.Writer       // its stderr; the plugin's log ("plugin:<id>") by default
	// Cancel is its protocol's notification that cancels a request, sent for a call whose context ends.
	Cancel *jsonrpc.Cancel
}

// maxRequests is how many of a plugin's calls to the host run at once.
const maxRequests = 64

// Processes runs process plugins: a child speaking JSON-RPC 2.0 over stdio, one
// message per line, each call it makes to the host checked by the guard. A plugin's process is confined by
// ossandbox to what its grants allow; your own config's runs as you, and so does a bundled plugin's (oriel itself).
type Processes struct {
	Methods   *Methods                         // what the processes may call; none if nil
	Log       func(plugin string) *slog.Logger // where stderr goes; discarded if nil
	Places    func(name string) []string       // a named fs scope's directories ("worktree"), for the sandbox
	StopAfter time.Duration                    // how long Stop waits after closing stdin before it kills; 2s if 0

	mu    sync.Mutex
	procs []*Process
}

// Process is one running process plugin.
type Process struct {
	Plugin  string
	Path    string
	Started time.Time

	cmd     *exec.Cmd
	conn    *jsonrpc.Conn
	done    chan struct{}
	err     error
	stopper time.Duration
}

// Spawn starts name, the plugin's own binary (relative to its directory) or a program its exec grant names.
func (ps *Processes) Spawn(p Caller, name string, o SpawnOpts) (*Process, error) {
	path, pre, err := ps.program(p, name)
	if err != nil {
		return nil, err
	}
	// A bundled plugin's program is oriel itself, as trusted as oriel; a GUI binary can't start under macOS's
	// deny-default profile either. Its calls to the host still meet the plugin's guard.
	_, bundled := p.Programs[name]
	cmd, tmp, err := ps.command(p, path, append(pre, o.Args...), bundled, o.Env)
	if err != nil {
		return nil, err
	}
	cmd.Dir = cmp.Or(o.Dir, p.Dir)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	// Wait doesn't close a pipe of ours, so the reader gets everything written before the exit.
	stdout, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout = w
	stderr := o.Stderr
	var lines *logs.Lines
	if stderr == nil {
		if ps.Log != nil {
			lines = &logs.Lines{Log: ps.Log(p.ID), Level: slog.LevelInfo}
			stderr = lines
		} else {
			stderr = io.Discard
		}
	}
	cmd.Stderr = stderr
	err = cmd.Start()
	_ = w.Close()
	if err != nil {
		_ = stdout.Close()
		if tmp != "" {
			_ = os.RemoveAll(tmp)
		}
		return nil, err
	}
	pr := &Process{Plugin: p.ID, Path: path, Started: time.Now(), cmd: cmd, done: make(chan struct{}), stopper: ps.StopAfter}
	pr.conn = jsonrpc.NewConn(stdout, stdin, ps.handlers(p, o), jsonrpc.Options{Version: "2.0", Cancel: o.Cancel})
	ps.mu.Lock()
	ps.procs = append(ps.procs, pr)
	ps.mu.Unlock()
	go func() {
		err := cmd.Wait()
		select {
		case <-pr.conn.Done():
		case <-time.After(pr.stopAfter()):
		}
		_ = pr.conn.Close()
		if lines != nil {
			_ = lines.Close()
		}
		if tmp != "" {
			_ = os.RemoveAll(tmp)
		}
		pr.err = err
		ps.mu.Lock()
		ps.procs = slices.DeleteFunc(ps.procs, func(x *Process) bool { return x == pr })
		ps.mu.Unlock()
		close(pr.done)
		if o.Exit != nil {
			o.Exit(err)
		}
	}()
	return pr, nil
}

// command is the command that runs path with args for p, its environment with env: in p's sandbox unless p is
// trusted or the program is bundled, with tmp the sandbox's temporary directory, to remove once it exits.
func (ps *Processes) command(p Caller, path string, args []string, bundled bool, env []string) (cmd *exec.Cmd, tmp string, err error) {
	var data []string
	if p.Data != "" {
		if err := os.MkdirAll(p.Data, 0o700); err != nil {
			return nil, "", err
		}
		data = []string{EnvData + "=" + p.Data}
	}
	if p.Trusted() || bundled {
		cmd = exec.Command(path, args...)
		cmd.Env = append(append(os.Environ(), data...), env...)
		return cmd, "", nil
	}
	if tmp, err = os.MkdirTemp("", "oriel-plugin-"); err != nil {
		return nil, "", err
	}
	prof := ProfileFor(p, ps.Places)
	prof.Write = append(prof.Write, tmp)
	if p.Data != "" {
		prof.Write = append(prof.Write, RealPath(p.Data))
	}
	if cmd, err = ossandbox.Command(prof, path, args...); err != nil {
		_ = os.RemoveAll(tmp)
		return nil, "", fmt.Errorf("%s: can't sandbox its process: %w", p.ID, err)
	}
	cmd.Env = append(append(pluginEnv(tmp), data...), env...)
	return cmd, tmp, nil
}

// handlers answer p's process: o's handlers first, then the host's methods, at most maxRequests at once.
func (ps *Processes) handlers(p Caller, o SpawnOpts) jsonrpc.Handlers {
	running := make(chan struct{}, maxRequests)
	return jsonrpc.Handlers{
		Request: func(r *jsonrpc.Request) {
			running <- struct{}{}
			go func() {
				defer func() { <-running }()
				if o.Request != nil {
					if res, ok, err := o.Request(r.Method, r.Params); ok {
						_ = r.Reply(res, err)
						return
					}
				}
				if ps.Methods == nil {
					_ = r.Reply(nil, &jsonrpc.Error{Code: jsonrpc.MethodNotFound, Message: "no host method " + r.Method})
					return
				}
				_ = r.Reply(ps.Methods.Call(context.Background(), p, r.Method, r.Params))
			}()
		},
		Notify: func(method string, params json.RawMessage) {
			if o.Notify != nil {
				if _, ok, _ := o.Notify(method, params); ok {
					return
				}
			}
			if ps.Methods != nil {
				_, _ = ps.Methods.Call(context.Background(), p, method, params)
			}
		},
	}
}

// program is the path of what p asked to run, and the arguments it goes before p's: its own file or one of its
// Programs needs no grant, anything else its exec grant.
func (ps *Processes) program(p Caller, name string) (string, []string, error) {
	if name == "" {
		return "", nil, errors.New("no program")
	}
	if argv, ok := p.Programs[name]; ok && len(argv) > 0 {
		return argv[0], slices.Clone(argv[1:]), nil
	}
	path, err := ps.file(p, name)
	return path, nil, err
}

func (ps *Processes) file(p Caller, name string) (string, error) {
	if own := p.Path(name); p.Dir != "" && !filepath.IsAbs(Expand(name)) && fileExists(own) && p.Own(own) {
		return own, nil
	}
	prog, err := p.CheckProgram(name, "")
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(prog) {
		if prog, err = exec.LookPath(prog); err != nil {
			return "", err
		}
	}
	return RealPath(prog), nil
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// pluginEnv is what a sandboxed process gets of an environment: a PATH, its own temp dir as home, the locale. The
// user's own variables (tokens among them) stay out.
func pluginEnv(tmp string) []string {
	env := []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=" + tmp, "TMPDIR=" + tmp}
	for _, k := range []string{"LANG", "LC_ALL", "TZ"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// ProfileFor is the OS sandbox a plugin's process gets: its own directory to read, its fs grants, the programs its
// exec grant names, and the TCP ports of its net grant's hosts (443 for a host with none).
func ProfileFor(p Caller, places func(string) []string) ossandbox.Profile {
	var prof ossandbox.Profile
	if p.Dir != "" {
		prof.Read = append(prof.Read, RealPath(p.Dir))
	}
	if p.Guard == nil {
		return prof
	}
	resolve := func(s string) []string {
		if s == "worktree" || s == "config" {
			if places == nil {
				return nil
			}
			return places(s)
		}
		return []string{Expand(s)}
	}
	for _, g := range p.Guard.Declared(p.ID) {
		for _, s := range g.Scope {
			switch g.Cap {
			case CapFSRead:
				prof.Read = append(prof.Read, resolve(s)...)
			case CapFSWrite:
				prof.Write = append(prof.Write, resolve(s)...)
			case CapExec:
				if path, err := exec.LookPath(Expand(s)); err == nil {
					prof.Exec = append(prof.Exec, path)
				}
			case CapNet:
				port := 443
				if _, ps, err := net.SplitHostPort(s); err == nil {
					if n, err := strconv.Atoi(ps); err == nil {
						port = n
					}
				}
				if !slices.Contains(prof.Ports, port) {
					prof.Ports = append(prof.Ports, port)
				}
			}
		}
	}
	return prof
}

// List is every process running, oldest first.
func (ps *Processes) List() []*Process {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return slices.Clone(ps.procs)
}

// Close stops every process.
func (ps *Processes) Close() {
	var wg sync.WaitGroup
	for _, pr := range ps.List() {
		wg.Add(1)
		go func() { defer wg.Done(); _ = pr.Stop() }()
	}
	wg.Wait()
}

// Call sends a request and waits for its result.
func (pr *Process) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	return pr.conn.CallRaw(ctx, method, params)
}

// Notify sends a notification.
func (pr *Process) Notify(method string, params any) error { return pr.conn.Notify(method, params) }

// Pid is its process id.
func (pr *Process) Pid() int { return pr.cmd.Process.Pid }

// Done is closed once it has stopped.
func (pr *Process) Done() <-chan struct{} { return pr.done }

// Err is why it stopped, once Done: nil for a clean exit.
func (pr *Process) Err() error {
	select {
	case <-pr.done:
		return pr.err
	default:
		return nil
	}
}

// Stop closes its stdin, which a plugin takes as the end, and kills it if it hasn't gone a little later.
func (pr *Process) Stop() error {
	_ = pr.conn.Close()
	select {
	case <-pr.done:
	case <-time.After(pr.stopAfter()):
		_ = pr.cmd.Process.Kill()
		<-pr.done
	}
	return nil
}

func (pr *Process) stopAfter() time.Duration {
	if pr.stopper == 0 {
		return 2 * time.Second
	}
	return pr.stopper
}
