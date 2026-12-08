package mcptools

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/agent/mcptools/mcpstdio"
	"github.com/liamg/oriel/internal/isolate"
	"github.com/liamg/oriel/internal/waitfor"
)

// ref:   acp/docs/session-setup.mdx#Stdio Transport
// quote: "All Agents **MUST** support connecting to MCP servers via stdio (standard input/output)."
// `oriel hook mcp` answers initialize itself and passes the tools to the session's socket.
func TestServeOverStdio(t *testing.T) {
	isolate.Test(t)
	s, err := Serve(func() []agent.Tool {
		return []agent.Tool{agenttest.Echo, {Name: "fail", ReadOnly: true, Call: func(context.Context, json.RawMessage) (string, error) {
			return "", io.ErrUnexpectedEOF
		}}, {Name: "look", ReadOnly: true, Call: func(context.Context, json.RawMessage) (string, error) {
			return agent.ImageResult("the window", agent.ToolImage{MIME: "image/png", Data: []byte("PNG")}), nil
		}}}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	code := make(chan int, 1)
	go func() {
		code <- mcpstdio.Main(inR, outW, io.Discard, []string{SockEnv + "=" + s.Path()})
		_ = outW.Close()
	}()
	out := bufio.NewReader(outR)
	send := func(msg string) string {
		t.Helper()
		if _, err := io.WriteString(inW, msg+"\n"); err != nil {
			t.Error(err)
		}
		line, err := out.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		return line
	}
	if got := send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`); !strings.Contains(got, `"protocolVersion":"2025-03-26"`) || !strings.Contains(got, `"name":"oriel"`) {
		t.Errorf("initialize = %s", got)
	}
	if got := send(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`); !strings.Contains(got, `"name":"echo"`) || !strings.Contains(got, `"readOnlyHint":true`) {
		t.Errorf("tools/list = %s", got)
	}
	if got := send(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"text":"hi"}}}`); !strings.Contains(got, `"text":"echo: hi"`) || !strings.Contains(got, `"isError":false`) {
		t.Errorf("tools/call = %s", got)
	}
	if got := send(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"fail"}}`); !strings.Contains(got, `"isError":true`) {
		t.Errorf("a failing tool = %s", got)
	}
	// ref:   acp/docs/content.mdx#Content Types
	// quote: "The Agent Client Protocol uses the same `ContentBlock` structure as the [Model Context Protocol (MCP)]"
	if got := send(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"look"}}`); !strings.Contains(got, `{"type":"text","text":"the window"}`) ||
		!strings.Contains(got, `{"type":"image","data":"UE5H","mimeType":"image/png"}`) {
		t.Errorf("a tool's picture = %s", got)
	}
	if err := inW.Close(); err != nil {
		t.Fatal(err)
	}
	if c := waitfor.Recv(t, "Main to return at EOF", code); c != 0 {
		t.Errorf("exit = %d", c)
	}
}

// A tool offered after the server started is listed, and the client is told the list changed.
func TestToolsChangeAfterTheStart(t *testing.T) {
	isolate.Test(t)
	var mu sync.Mutex
	tools := []agent.Tool{agenttest.Echo}
	s, err := Serve(func() []agent.Tool {
		mu.Lock()
		defer mu.Unlock()
		return tools
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	code := make(chan int, 1)
	go func() {
		code <- mcpstdio.Main(inR, outW, io.Discard, []string{SockEnv + "=" + s.Path()})
		_ = outW.Close()
	}()
	out := bufio.NewReader(outR)
	read := func() string {
		t.Helper()
		line, err := out.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		return line
	}
	if _, err := io.WriteString(inW, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`+"\n"); err != nil {
		t.Fatal(err)
	}
	if got := read(); !strings.Contains(got, `"listChanged":true`) {
		t.Errorf("initialize = %s", got)
	}

	late := agenttest.Echo
	late.Name = "linear_issue"
	mu.Lock()
	tools = append(tools, late)
	mu.Unlock()
	if _, err := io.WriteString(inW, `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`+"\n"); err != nil {
		t.Fatal(err)
	}
	got := read() + read()
	if !strings.Contains(got, `"name":"linear_issue"`) || !strings.Contains(got, `"method":"notifications/tools/list_changed"`) {
		t.Errorf("after a tool was added = %s", got)
	}
	if err := inW.Close(); err != nil {
		t.Fatal(err)
	}
	waitfor.Recv(t, "Main to return at EOF", code)
}

// However long the temp directory, the socket's path fits sun_path whatever MkdirTemp's random suffix.
func TestSocketPathFitsUnderALongTempDir(t *testing.T) {
	isolate.Test(t)
	for _, n := range []int{60, 70, 75, 80, 120} {
		base := os.TempDir()
		long := filepath.Join(base, strings.Repeat("d", max(1, n-len(base)-1)))
		if err := os.MkdirAll(long, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("TMPDIR", long)
		s, err := Serve(func() []agent.Tool { return nil })
		if err != nil {
			t.Fatalf("TMPDIR of %d bytes: %v", len(long), err)
		}
		if got := len(filepath.Dir(filepath.Dir(s.Path()))) + len(sockTail); got > sockPathMax {
			t.Errorf("TMPDIR of %d bytes: the path can reach %d bytes", len(long), got)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// Outside a sandbox the agent starts this binary on the host socket; inside one, the sandbox's oriel on the
// socket's end there.
func TestEntry(t *testing.T) {
	host := Entry("/tmp/s.sock", "/opt/oriel", nil)
	if host.Command != "/opt/oriel" || host.Env[SockEnv] != "/tmp/s.sock" || strings.Join(host.Args, " ") != "hook mcp" {
		t.Errorf("on the host: %+v", host)
	}
	in := Entry("/tmp/s.sock", "/opt/oriel", &agent.Sandbox{Name: "box", HookSocket: "/run/oriel/hook.sock"})
	if in.Command != "oriel" || in.Env[SockEnv] != "/run/oriel/hook.sock" {
		t.Errorf("in a sandbox: %+v", in)
	}
}
