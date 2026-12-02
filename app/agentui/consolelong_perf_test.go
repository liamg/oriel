//go:build perf && !race

package agentui_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/app/apptest"
	"github.com/liamg/oriel/app/apptest/rig"
	"github.com/liamg/oriel/core"
)

// longTranscript emits n turns of prose, thinking, a read and a shell call, each of a realistic size.
func longTranscript(a *agenttest.FakeSession, n int) {
	prose := strings.Repeat("The limiter exposes **ResetAt**, so the handler can say when to retry. ", 30)
	out := strings.Repeat("ok  \tgithub.com/example/pricing\t0.2s\n", 150)
	for i := range n {
		a.Emit(agent.Message{ID: fmt.Sprint("m", i), Role: core.ItemAssistant, Text: fmt.Sprintf("## Step %d\n\n%s\n\n- one\n- two\n", i, prose)})
		a.Emit(agent.Message{ID: fmt.Sprint("th", i), Role: core.ItemThinking, Text: prose})
		a.Emit(agent.ToolCall{ID: fmt.Sprint("t", i), Tool: "Bash", Input: rig.ToolInput(map[string]string{"command": "go test ./..."})})
		a.Emit(agent.ToolResult{ID: fmt.Sprint("t", i), Output: out})
	}
}

// keyLatency is how long typed characters take to show in the composer, on average.
func keyLatency(t *testing.T, w *apptest.Window, a *agenttest.FakeSession, stream bool) time.Duration {
	w.ClickAccess("Message the agent")
	var total time.Duration
	const keys = 20
	for i := range keys {
		if stream {
			a.Emit(agent.Message{ID: "live", Role: core.ItemAssistant, Text: strings.Repeat("streaming prose ", 40+i), Partial: true})
		}
		want := fmt.Sprint("k", i, "z")
		start := time.Now()
		w.TypeText(want)
		w.WaitText(want)
		total += time.Since(start)
		w.TypeKeys(strings.Repeat("<BS>", len(want)))
	}
	return total / keys
}

func consoleKeyLatency(t *testing.T, turns int, stream bool) time.Duration {
	w, a, _ := apptest.ConsoleWindow(t)
	a.Emit(agent.TurnStart{})
	longTranscript(a, turns)
	w.WaitText(fmt.Sprint("Step ", turns-1))
	w.Idle()
	return keyLatency(t, w, a, stream)
}

// Typing in the console doesn't slow with the transcript: a full one costs what a short one does.
func TestConsoleTypingWithLongTranscriptBudget(t *testing.T) {
	for _, stream := range []bool{false, true} {
		few, many := consoleKeyLatency(t, 2, stream), consoleKeyLatency(t, 500, stream)
		t.Logf("streaming=%v: a key over 8 items %v; over 2000 %v", stream, few, many)
		if many > 2*few+5*time.Millisecond {
			t.Errorf("streaming=%v: a key takes %v over 2000 items, against %v over 8", stream, many, few)
		}
	}
}
