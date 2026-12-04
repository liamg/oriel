package github

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/liamg/oriel/internal/useragent"
)

// HTTP calls the API at Base (https://api.github.com/, or a fake's) with a token.
type HTTP struct {
	Base   string
	Token  string
	Client *http.Client // http.DefaultClient if nil
	Limits *Limits      // keeps the rate limits GitHub's answers report, if set
}

func (h HTTP) Do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	base := strings.TrimSuffix(h.Base, "/")
	if path == "graphql" {
		base = strings.TrimSuffix(base, "/v3") // an Enterprise server's GraphQL is /api/graphql, beside /api/v3
	}
	req, err := http.NewRequestWithContext(ctx, method, base+"/"+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if h.Token != "" {
		req.Header.Set("Authorization", "Bearer "+h.Token)
	}
	useragent.Set(req)
	c := h.Client
	if c == nil {
		c = http.DefaultClient
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	h.Limits.note(resp.Header)
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(b, &e) != nil || e.Message == "" {
			e.Message = strings.TrimSpace(string(b))
		}
		return &Error{Status: resp.StatusCode, Message: e.Message}
	}
	return decode(b, out)
}

func decode(b []byte, out any) error {
	switch o := out.(type) {
	case nil:
		return nil
	case *string:
		*o = string(b)
		return nil
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil
	}
	return json.Unmarshal(b, out)
}
