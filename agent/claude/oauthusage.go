package claude

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/liamg/oriel/agent"
	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/clock"
)

// UsageAPI is where Claude Code's own /usage reads the plan's windows from, with the sign-in's OAuth token. It asks no
// model anything, so it bills nothing.
const UsageAPI = "https://api.anthropic.com/api/oauth/usage"

// usageWindows are the windows the API names, in the order they're shown.
var usageWindows = []string{"five_hour", "seven_day", "seven_day_opus", "seven_day_sonnet"}

// apiUsage reads the plan's windows from url with the host's sign-in. ok is false when there's no sign-in to use, or
// its token has run out: the /usage probe then reads them, and claude refreshes the token as it starts.
func (p *Provider) apiUsage(ctx context.Context, client *http.Client, url string) (u core.ProviderUsage, ok bool, err error) {
	l, ok := p.box.HostLogin()
	if !ok || l.AccessToken() == "" || time.Until(l.Expiry()) < time.Minute {
		return core.ProviderUsage{}, false, nil
	}
	status, b, wait, err := askUsageAPI(ctx, client, url, l.AccessToken())
	if err != nil {
		return core.ProviderUsage{}, true, err
	}
	if status != http.StatusOK {
		return core.ProviderUsage{}, true, &usageAPIError{Status: status, RetryAfter: wait, Token: l.AccessToken()}
	}
	u, err = parseAPIUsage(b)
	return u, true, err
}

// usageAPIError is the usage API answering other than 200: RetryAfter is how long it asked to be left, 0 when it
// didn't say, and Token the token it was asked with.
type usageAPIError struct {
	Status     int
	RetryAfter time.Duration
	Token      string
}

func (e *usageAPIError) Error() string {
	return fmt.Sprintf("claude: the usage API answered %d %s", e.Status, http.StatusText(e.Status))
}

// askUsageAPI asks the usage API at url with an OAuth access token, and says what it answered and its Retry-After.
func askUsageAPI(ctx context.Context, client *http.Client, url, token string) (status int, body []byte, wait time.Duration, err error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("anthropic-beta", "oauth-2025-04-20")
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && secs > 0 {
		wait = time.Duration(secs) * time.Second
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, body, wait, err
}

// VerifyLogin asks the usage API, which asks no model, whether this machine's sign-in (read afresh: the Keychain's
// may have just been renewed) works. A token past its end is refused; one the API answers 401 or 403 is refused.
func (p *Provider) VerifyLogin(ctx context.Context) agent.LoginVerdict {
	l, ok := p.box.FreshHostLogin()
	if !ok || l.AccessToken() == "" {
		return agent.LoginUnknown // no sign-in in Claude's files: an API key, or the state file alone
	}
	if !l.Expiry().IsZero() && time.Until(l.Expiry()) <= 0 {
		return agent.LoginRefused
	}
	status, _, _, err := askUsageAPI(ctx, cmp.Or(p.HTTP, http.DefaultClient), cmp.Or(p.UsageURL, UsageAPI), l.AccessToken())
	switch {
	case err != nil:
		return agent.LoginUnknown
	case status == http.StatusOK:
		return agent.LoginAccepted
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return agent.LoginRefused
	}
	return agent.LoginUnknown
}

var _ agent.LoginVerifier = (*Provider)(nil)

// parseAPIUsage reads the usage API's answer: a window per kind, its utilization a percentage.
func parseAPIUsage(b []byte) (core.ProviderUsage, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(b, &doc); err != nil {
		return core.ProviderUsage{}, fmt.Errorf("claude: the usage API's answer: %w", err)
	}
	var rls []rateLimit
	for _, kind := range usageWindows {
		var w *struct {
			Utilization *float64 `json:"utilization"`
			ResetsAt    string   `json:"resets_at"`
		}
		if json.Unmarshal(doc[kind], &w) != nil || w == nil || w.Utilization == nil {
			continue
		}
		rls = append(rls, rateLimit{Kind: kind, PercentUsed: *w.Utilization, ResetsAt: w.ResetsAt})
	}
	if len(rls) == 0 {
		return core.ProviderUsage{}, fmt.Errorf("claude: the usage API named none of %v", slices.Clone(usageWindows))
	}
	u := usageOf(rls)
	u.Source = "Anthropic's usage API, with Claude Code's sign-in"
	return u, nil
}

const (
	// turnReadEvery is the least time between the usage API reads turns ask for, across every session.
	turnReadEvery = 5 * time.Minute
	// turnReadWaitMax caps how long a refusal holds those reads off.
	turnReadWaitMax = time.Hour
)

// turnUsage reads the plan's windows from the usage API for a turn whose response carried no rate-limit headers (a
// proxy in front of Anthropic can strip them). It reads at most once each turnReadEvery across every session, holds
// off as long as a 429 or 403 asks (turnReadEvery when it doesn't say), and never again with a token the API refused.
func (p *Provider) turnUsage(ctx context.Context) (core.ProviderUsage, bool) {
	l, signed := p.box.HostLogin()
	clk := clock.Or(p.clock)
	p.usage.mu.Lock()
	now := clk.Now()
	if !signed || now.Before(p.usage.turnNext) || l.AccessToken() == p.usage.refused {
		p.usage.mu.Unlock()
		return core.ProviderUsage{}, false
	}
	p.usage.turnNext = now.Add(turnReadEvery)
	p.usage.mu.Unlock()
	u, ok, err := p.apiUsage(ctx, cmp.Or(p.HTTP, http.DefaultClient), cmp.Or(p.UsageURL, UsageAPI))
	var refusal *usageAPIError
	if errors.As(err, &refusal) {
		p.usage.mu.Lock()
		switch refusal.Status {
		case http.StatusUnauthorized:
			p.usage.refused = refusal.Token
		case http.StatusTooManyRequests, http.StatusForbidden:
			wait := min(cmp.Or(refusal.RetryAfter, turnReadEvery), turnReadWaitMax)
			p.usage.turnNext = now.Add(wait)
		}
		p.usage.mu.Unlock()
	}
	if !ok || err != nil {
		return core.ProviderUsage{}, false
	}
	u.Source = "Anthropic's usage API, after a turn whose response had no rate-limit headers"
	p.usage.remember(u)
	return u, true
}
