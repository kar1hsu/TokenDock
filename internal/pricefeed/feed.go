// Package pricefeed fetches a public catalog. Its input contains no local
// identifiers, usage data, file paths or credentials.
package pricefeed

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

const endpoint = "https://models.dev/api.json"
const maxBytes = 32 << 20

var invalid = errors.New("invalid pricing catalog")

func Fetch(ctx context.Context) (usage.Catalog, error) {
	return fetch(ctx, http.DefaultTransport)
}

func fetch(ctx context.Context, transport http.RoundTripper) (usage.Catalog, error) {
	client := http.Client{
		Transport: transport, Timeout: 20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > maxBytes {
		return nil, invalid
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, invalid
	}
	return parse(data)
}

type units struct {
	Input  *float64 `json:"input"`
	Output *float64 `json:"output"`
	Read   *float64 `json:"cache_read"`
	Write  *float64 `json:"cache_write"`
}

func (u units) prices() (usage.Prices, bool) {
	if u.Input == nil || u.Output == nil {
		return usage.Prices{}, false
	}
	// Without a separate cache rate, charge that portion as regular input.
	if u.Read == nil {
		u.Read = u.Input
	}
	if u.Write == nil {
		u.Write = u.Input
	}
	var p usage.Prices
	for _, field := range []struct {
		src *float64
		dst *int64
	}{
		{u.Input, &p.Input}, {u.Output, &p.Output}, {u.Read, &p.Read}, {u.Write, &p.Write},
	} {
		n := *field.src * 1000
		if n < 0 || n > 1e9 || math.Abs(n-math.Round(n)) > 1e-6 {
			return usage.Prices{}, false
		}
		*field.dst = int64(math.Round(n))
	}
	return p, true
}

type model struct {
	ID         string
	Modalities struct{ Output []string }
	Cost       struct {
		units
		Tiers []struct {
			units
			Tier struct {
				Type string
				Size int64
			}
		}
	}
}

func (m model) price() (usage.SyncedPrice, bool) {
	if len(m.Modalities.Output) > 0 && (len(m.Modalities.Output) != 1 || m.Modalities.Output[0] != "text") {
		return usage.SyncedPrice{}, false
	}
	var p usage.SyncedPrice
	var ok bool
	if p.Prices, ok = m.Cost.prices(); !ok {
		return p, false
	}
	switch len(m.Cost.Tiers) {
	case 0:
	case 1:
		t := m.Cost.Tiers[0]
		if t.Tier.Type != "context" || t.Tier.Size <= 0 {
			return p, false
		}
		p.Threshold = t.Tier.Size
		if p.Long, ok = t.prices(); !ok {
			return p, false
		}
	default:
		return p, false // Never flatten an unsupported tier structure.
	}
	return p, p.Valid()
}

func parse(data []byte) (usage.Catalog, error) {
	// Only canonical providers supply rates. Reseller and routing entries
	// for the same model may use different names, tiers and markups.
	var providers map[string]json.RawMessage
	if json.Unmarshal(data, &providers) != nil {
		return nil, invalid
	}
	out := usage.Catalog{}
	for provider, prefix := range map[string]string{"openai": "gpt-", "anthropic": "claude-", "google": "gemini-"} {
		var src struct {
			ID     string
			Models map[string]json.RawMessage
		}
		if json.Unmarshal(providers[provider], &src) != nil || src.ID != provider {
			return nil, invalid
		}
		before := len(out)
		for id, raw := range src.Models {
			if !strings.HasPrefix(id, prefix) || id != strings.ToLower(id) || !usage.EditableModel(id) || strings.ContainsAny(id, " /:") {
				continue
			}
			var m model
			if json.Unmarshal(raw, &m) != nil || m.ID != id {
				continue
			}
			if p, ok := m.price(); ok {
				out[id] = p
			}
		}
		if len(out) == before {
			return nil, invalid
		}
	}
	return out, nil
}
