package pricefeed

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

const fixture = `{
 "openai":{"id":"openai","models":{
   "gpt-6.3-astra":{"id":"gpt-6.3-astra","cost":{"input":8,"output":40,"cache_read":0.4,"cache_write":10,
     "tiers":[{"input":16,"output":60,"cache_read":0.8,"cache_write":20,"tier":{"type":"context","size":272000}}]}},
   "gpt-bad":{"id":"gpt-bad","cost":{"input":-1,"output":12}},
   "gpt-image":{"id":"gpt-image","modalities":{"output":["image"]},"cost":{"input":1,"output":2}},
   "gpt-null":{"id":"gpt-null","cost":{"input":1,"output":null}},
   "gpt-precision":{"id":"gpt-precision","cost":{"input":0.00001,"output":10}},
   "gpt-tier":{"id":"gpt-tier","cost":{"input":1,"output":2,"tiers":[{"tier":{"type":"other"}}]}},
   "gpt-mismatch":{"id":"gpt-other","cost":{"input":1,"output":2}},
   "codex-auto-review":{"id":"codex-auto-review","cost":{"input":1,"output":2}}
 }},
 "anthropic":{"id":"anthropic","models":{"claude-x":{"id":"claude-x","cost":{"input":0.1,"output":0.5,"cache_read":0.01,"cache_write":0.125}}}},
 "google":{"id":"google","models":{"gemini-4-neon":{"id":"gemini-4-neon","cost":{"input":3,"output":15,"cache_read":0.15}}}},
 "router":{"id":"router","models":{"gpt-6.3-astra":{"id":"gpt-6.3-astra","cost":{"input":999,"output":999}}}}
}`

type transportFunc func(*http.Request) (*http.Response, error)

func (fn transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestFixedPublicRequestAndTariffs(t *testing.T) {
	rates, err := fetch(t.Context(), transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != endpoint || req.Method != "GET" || req.Body != nil || len(req.Header) != 1 || req.Header.Get("Accept") != "application/json" {
			t.Fatal("unexpected request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fixture))}, nil
	}))
	if err != nil || len(rates) != 3 {
		t.Fatal(err, rates)
	}
	a := rates["gpt-6.3-astra"]
	if a.Input != 8000 || a.Threshold != 272000 || a.Long.Output != 60000 || rates["claude-x"].Write != 125 || rates["gemini-4-neon"].Write != 3000 {
		t.Fatal(rates)
	}
	book := usage.PriceBook{Synced: rates}
	if r := book.Lookup("google/gemini-4-neon-high"); !r.Synced || r.Read != 150 {
		t.Fatal(r)
	}
}

func TestBadCatalogAndRedirectsFailClosed(t *testing.T) {
	for _, data := range []string{fixture + "{}", "{}", "not JSON", strings.Replace(fixture, "anthropic", "other", 1), strings.Replace(fixture, "0.125", "-1", 1)} {
		if _, err := parse([]byte(data)); err == nil {
			t.Fatal("accepted invalid feed")
		}
	}
	for _, code := range []int{200, 302, 429, 503} {
		calls := 0
		_, err := fetch(t.Context(), transportFunc(func(req *http.Request) (*http.Response, error) {
			calls++
			r := &http.Response{StatusCode: code, Header: http.Header{"Location": {"https://other.example/"}}, Body: io.NopCloser(strings.NewReader(fixture))}
			if code == 200 {
				r.ContentLength = maxBytes + 1
			}
			return r, nil
		}))
		if err == nil || calls != 1 {
			t.Fatal(code, err, calls)
		}
	}
}

// Normal tests are fully offline. This explicit smoke test exercises only the
// public endpoint, never a local database or an installed AI client.
func TestLivePriceCatalog(t *testing.T) {
	if os.Getenv("TOKENDOCK_LIVE_PRICES") != "1" {
		t.Skip("set TOKENDOCK_LIVE_PRICES=1")
	}
	book, err := Fetch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Log("validated model count", len(book))
}
