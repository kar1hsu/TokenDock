package usage

import (
	"strings"
	"testing"
)

func TestCodexServiceTier(t *testing.T) {
	p := Parser{Tool: Codex}
	const line = `{"type":"token_usage_record","timestamp":"2026-12-12T04:00:00Z","payload":{"response_id":"r","usage":{"input_tokens":100,"cached_input_tokens":70,"output_tokens":20}}}`
	for i, tc := range []struct {
		context string
		fast    bool
	}{
		{`{"type":"turn_context","payload":{"model":"gpt-6.3-astra"}}`, false},
		{`{"type":"turn_context","payload":{"service_tier":"priority"}}`, true},
		{`{"type":"turn_context","payload":{"turn_id":"t"}}`, true},
		{`{"type":"turn_context","payload":{"service_tier":null}}`, false},
		{`{"type":"event_msg","payload":{"type":"thread_settings_applied","thread_settings":{"model":"gpt-6.3-astra","service_tier":"fast"}}}`, true},
		{`{"type":"event_msg","payload":{"type":"thread_settings_applied","thread_settings":{"model":"gpt-6.3-astra"}}}`, false},
		{`{"type":"user","payload":{"type":"thread_settings_applied","thread_settings":{"service_tier":"fast"}}}`, false},
		{`{"type":"turn_context","payload":{"service_tier":"fast"}}`, true},
		{`{"type":"session_meta","payload":{"id":"another"}}`, false},
	} {
		if _, err := p.Parse([]byte(tc.context)); err != nil {
			t.Fatal(i, err)
		}
		e, err := p.Parse([]byte(line))
		if err != nil || e == nil || e.Fast != tc.fast {
			t.Fatal(i, e, err)
		}
		override := `"fast"`
		if tc.fast {
			override = "null"
		}
		e, err = p.Parse([]byte(strings.Replace(line, `"usage":`, `"service_tier":`+override+`,"usage":`, 1)))
		if err != nil || e == nil || e.Fast == tc.fast || p.Cursor.Fast != tc.fast {
			t.Fatal("per-response tier", i, e, err)
		}
	}
}

func TestLocalPricesAndFastLongContext(t *testing.T) {
	const id = "gpt-6.3-astra"
	r := Record{Tool: Codex, Model: "OpenAI/" + id, Counts: Counts{Input: 272000, Read: 100000, Write: 1000, Output: 500}}
	base := r.Totals().Cost
	if base.NanoUSD() != 171000*8000+100000*400+1000*10000+500*40000 {
		t.Fatal(base)
	}
	r.Fast = true
	fast := r.Totals().Cost
	if fast.Fast != 1 || fast.FastExtra != base.NanoUSD() || fast.NanoUSD() != 2*base.NanoUSD() {
		t.Fatal(fast)
	}
	r.Input++
	long := r.Totals().Cost
	if long.Input != 4*171001*8000 || long.Read != 4*base.Read || long.Write != 4*base.Write || long.Output != 3*base.Output || long.FastExtra*2 != long.NanoUSD() {
		t.Fatal(long)
	}
	book := PriceBook{id: usd(1, .1, 1.25, 5)}
	book.Apply(&r)
	if c := r.Totals().Cost; c.Custom != 1 || c.Fast != 1 || c.Output != 500*5000*3 || c.Read != 4*100000*100 {
		t.Fatal(c)
	}
	if row := book.Lookup(r.Model); !row.Custom || row.Exact || row.Prices != book[id] || row.Threshold != 272000 {
		t.Fatal(row)
	}
	book["openai/"+id] = Prices{}
	book.Apply(&r)
	if c := r.Totals().Cost; c.Priced != 1 || c.NanoUSD() != 0 || c.Custom != 1 {
		t.Fatal(c)
	}
	PriceBook(nil).Apply(&r)
	if r.Totals().Cost != long {
		t.Fatal("lost bundled price")
	}
	r.Tool = Gravity
	if c := r.Totals().Cost; c.Fast != 0 || c.NanoUSD() != long.FastExtra {
		t.Fatal(c)
	}
	r.Tool, r.Model = Codex, "private-model"
	if c := r.Totals().Cost; c.Unpriced != 1 || c.Fast != 0 {
		t.Fatal(c)
	}
	book[r.Model] = usd(1, 1, 1, 1)
	book.Apply(&r)
	if c := r.Totals().Cost; c.Fast != 0 || c.NanoUSD() != r.Total()*1000 {
		t.Fatal(c)
	}
	r.Model = AutoReviewModel
	book[r.Model] = usd(100, 100, 100, 100)
	book.Apply(&r)
	if c := r.Totals().Cost; c != (Estimate{Excluded: 1}) {
		t.Fatal(c)
	}
	for _, model := range []string{"", "未知模型", " bad", "bad\nname", AutoReviewModel, "OpenAI/CODEX-AUTO-REVIEW"} {
		if EditableModel(model) {
			t.Errorf("accepted %q", model)
		}
	}
}
