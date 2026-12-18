package usage

import (
	"slices"
	"strings"
)

// PriceBook belongs to one immutable report snapshot. Manual prices always
// win, including a manual base price for a dated or decorated model ID.
type PriceBook struct {
	Manual map[string]Prices
	Synced Catalog
}

type Catalog map[string]SyncedPrice

// SyncedPrice contains only numeric text tariffs. Long applies when the
// request's total input exceeds Threshold. Zero means a single tier.
type SyncedPrice struct {
	Prices
	Threshold int64
	Long      Prices
}

func (p SyncedPrice) Valid() bool {
	return p.Prices.Valid() && p.Input > 0 && p.Output > 0 &&
		(p.Threshold == 0 && p.Long == (Prices{}) ||
			p.Threshold > 0 && p.Long.Valid() && p.Long.Input > 0 && p.Long.Output > 0)
}

func (p Prices) Valid() bool {
	return min(p.Input, p.Output, p.Read, p.Write) >= 0 && max(p.Input, p.Output, p.Read, p.Write) <= 1_000_000_000
}

func EditableModel(name string) bool {
	return name != "" && name != "未知模型" && name == modelName(name) && !IsSystemReview(Codex, name)
}

func (book PriceBook) match(model, base string) (*Prices, *SyncedPrice) {
	for _, id := range []string{model, base} {
		if p, ok := book.Manual[id]; ok && p.Valid() {
			return &p, nil
		}
	}
	for _, id := range []string{model, base} {
		if p, ok := book.Synced[id]; ok && p.Valid() {
			return nil, &p
		}
	}
	return nil, nil
}

func (book PriceBook) Apply(r *Record) {
	r.custom, r.synced = nil, nil
	if len(book.Manual)+len(book.Synced) > 0 {
		r.custom, r.synced = book.match(strings.ToLower(r.Model), priceID(r.Model))
	}
}

type PriceRow struct {
	Model string
	Prices
	Threshold                                                  int64
	Known, Custom, Synced, Exact, Used, AllFivefold, CodexFast bool
	Base                                                       string
}

func (book PriceBook) Lookup(model string) PriceRow {
	model = strings.ToLower(strings.TrimSpace(model))
	base := priceID(model)
	t, ok := tariffs[base]
	row := PriceRow{Model: model, Base: base, Prices: t.standard, Threshold: t.threshold, AllFivefold: t.allFivefold, CodexFast: t.codexFast, Known: ok}
	if p, synced := book.match(model, base); p != nil {
		_, row.Exact = book.Manual[model]
		row.Prices, row.Known, row.Custom = *p, true, true
	} else if synced != nil {
		row.Prices, row.Known, row.Synced = synced.Prices, true, true
		row.Threshold = synced.Threshold
	}
	return row
}

// Put models seen in the local report first, including unpriced variants.
func (book PriceBook) Rows(buckets []Bucket) []PriceRow {
	names := map[string]bool{}
	for id := range tariffs {
		names[id] = false
	}
	for id := range book.Synced {
		names[id] = false
	}
	for id := range book.Manual {
		names[id] = false
	}
	for _, b := range buckets {
		if EditableModel(b.Model) {
			names[strings.ToLower(b.Model)] = true
		}
	}
	rows := make([]PriceRow, 0, len(names))
	for id, used := range names {
		r := book.Lookup(id)
		r.Used = used
		rows = append(rows, r)
	}
	slices.SortFunc(rows, func(a, b PriceRow) int {
		if a.Used != b.Used {
			if a.Used {
				return -1
			}
			return 1
		}
		if a.Custom != b.Custom {
			if a.Custom {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Model, b.Model)
	})
	return rows
}
