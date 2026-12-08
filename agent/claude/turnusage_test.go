package claude

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/agent/agenttest"
	"github.com/liamg/oriel/internal/clock/clocktest"
)

// usageAPI is a usage API that answers status (with Retry-After retry when it's set), counting what it's asked.
type usageAPI struct {
	srv    *httptest.Server
	asked  atomic.Int32
	status atomic.Int32
	retry  atomic.Value
}

func newUsageAPI(t *testing.T) *usageAPI {
	a := &usageAPI{}
	a.status.Store(http.StatusOK)
	a.retry.Store("")
	a.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.asked.Add(1)
		if s := int(a.status.Load()); s != http.StatusOK {
			if ra := a.retry.Load().(string); ra != "" {
				w.Header().Set("Retry-After", ra)
			}
			w.WriteHeader(s)
			return
		}
		_, _ = fmt.Fprint(w, `{"five_hour":{"utilization":22.0,"resets_at":"2026-12-08T13:20:00+00:00"},
			"seven_day":{"utilization":31.0,"resets_at":"2026-12-13T13:00:00+00:00"}}`)
	}))
	t.Cleanup(func() {
		a.srv.Client().CloseIdleConnections()
		a.srv.Close()
	})
	return a
}

// signedInAs writes a Claude sign-in with token into the home the test has, good for an hour.
func signedInAs(t *testing.T, token string) {
	t.Helper()
	home, _ := os.UserHomeDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	doc := fmt.Sprintf(`{"claudeAiOauth":{"accessToken":%q,"expiresAt":%d}}`, token, time.Now().Add(time.Hour).UnixMilli())
	if err := os.WriteFile(filepath.Join(home, ".claude", ".credentials.json"), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A turn whose response had no rate-limit headers (a proxy such as LiteLLM strips them) still brings the plan's
// windows: Oriel reads them from the usage API, which goes to Anthropic, not through the proxy. The reads turns ask
// for are one each five minutes for every session together.
func TestTurnWithoutRateLimitHeadersReadsTheUsageAPI(t *testing.T) {
	h := fakeHarness(t)
	t.Setenv("ORIEL_FAKE_NO_RATE_LIMITS", "1")
	signedInAs(t, "tok-1")
	p := h.Provider.(*Provider)
	clk := clocktest.New(time.Unix(0, 0))
	p.clock = clk
	isUpdate := func(ev agent.Event) bool { _, ok := ev.(agent.UsageUpdate); return ok }
	a, b := agenttest.Start(t, h), agenttest.Start(t, h)
	// Made after the sessions, so it's closed before their leak checks run.
	api := newUsageAPI(t)
	p.UsageURL, p.HTTP = api.srv.URL, api.srv.Client()

	a.Send("say hello")
	up := a.Wait("the plan's windows from the usage API", isUpdate).(agent.UsageUpdate)
	if w := up.Usage.Windows; len(w) != 2 || w[0].Used != .22 || w[1].Used != .31 || w[1].Name != "Current week (all models)" {
		t.Errorf("windows = %+v", up.Usage.Windows)
	}
	if n := api.asked.Load(); n != 1 {
		t.Errorf("the usage API was asked %d times for one turn", n)
	}

	clk.Advance(turnReadEvery)
	b.Send("say hello")
	b.Wait("another session's turn, five minutes on", isUpdate)
	if n := api.asked.Load(); n != 2 {
		t.Errorf("the usage API was asked %d times for two turns five minutes apart", n)
	}
}

// Within five minutes of the last read, no session's turn asks again; a 429 or 403 holds the reads off as long as
// its Retry-After says (five minutes when it says nothing, an hour at most); a 401 stops them until the token changes.
func TestTurnUsageReadsAreThrottledAcrossSessions(t *testing.T) {
	p := fakeProvider(t)
	signedInAs(t, "tok-1")
	api := newUsageAPI(t)
	p.UsageURL, p.HTTP = api.srv.URL, api.srv.Client()
	clk := clocktest.New(time.Unix(0, 0))
	p.clock = clk
	ctx := context.Background()
	read := func(want int32, what string) {
		t.Helper()
		_, _ = p.turnUsage(ctx)
		if n := api.asked.Load(); n != want {
			t.Fatalf("%s: the usage API has been asked %d times, want %d", what, n, want)
		}
	}

	if _, ok := p.turnUsage(ctx); !ok || api.asked.Load() != 1 {
		t.Fatalf("the first read: ok %v, asked %d", ok, api.asked.Load())
	}
	read(1, "again at once")
	clk.Advance(turnReadEvery - time.Second)
	read(1, "a second short of five minutes")
	clk.Advance(time.Second)
	read(2, "five minutes on")

	api.status.Store(http.StatusTooManyRequests)
	api.retry.Store("600")
	clk.Advance(turnReadEvery)
	read(3, "the read the 429 answers")
	clk.Advance(turnReadEvery)
	read(3, "five minutes into its ten")
	clk.Advance(turnReadEvery)
	read(4, "ten minutes on")

	api.status.Store(http.StatusForbidden)
	api.retry.Store("")
	clk.Advance(10 * time.Minute)
	read(5, "the read the 403 answers")
	clk.Advance(turnReadEvery - time.Second)
	read(5, "short of five minutes")
	clk.Advance(time.Second)
	read(6, "five minutes on")

	api.retry.Store("86400")
	clk.Advance(turnReadEvery)
	read(7, "the read asked to wait a day")
	clk.Advance(time.Hour)
	read(8, "an hour on, the most it waits")

	api.status.Store(http.StatusUnauthorized)
	api.retry.Store("")
	clk.Advance(time.Hour)
	read(9, "the read the 401 answers")
	clk.Advance(24 * time.Hour)
	read(9, "a day on, with the refused token")
	signedInAs(t, "tok-2")
	api.status.Store(http.StatusOK)
	read(10, "with a new token")
}
