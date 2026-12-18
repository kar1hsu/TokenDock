package usage

import (
	"slices"
	"strings"
)

// A PriceBook is an immutable set of local overrides for one report snapshot.
// Full model IDs win over normalized aliases. Bundled prices are never mutated.
type PriceBook map[string]Prices

func (p Prices) Valid() bool {
	return min(p.Input, p.Output, p.Read, p.Write) >= 0 && max(p.Input, p.Output, p.Read, p.Write) <= 1_000_000_000
}

func EditableModel(name string) bool {
	return name != "" && name != "未知模型" && name == modelName(name) && !IsSystemReview(Codex, name)
}

func (book PriceBook) custom(model string) (Prices, bool) {
	if len(book) == 0 {
		return Prices{}, false
	}
	value, ok := book[strings.ToLower(model)]
	if !ok {
		value, ok = book[priceID(model)]
	}
	return value, ok && value.Valid()
}

func (book PriceBook) Apply(r *Record) {
	r.custom = nil
	if p, ok := book.custom(r.Model); ok {
		r.custom = &p
	}
}

type PriceRow struct {
	Model string
	Prices
	Threshold                                          int64
	Known, Custom, Exact, Used, AllFivefold, CodexFast bool
	Base                                               string
}

func (book PriceBook) Lookup(model string) PriceRow {
	model = strings.ToLower(strings.TrimSpace(model))
	base := priceID(model)
	t, ok := tariffs[base]
	row := PriceRow{Model: model, Base: base, Prices: t.standard, Threshold: t.threshold, AllFivefold: t.allFivefold, CodexFast: t.codexFast, Known: ok}
	if p, custom := book.custom(model); custom {
		_, row.Exact = book[model]
		row.Prices, row.Known, row.Custom = p, true, true
	}
	return row
}

// Put models seen in the local report first, including unpriced variants.
func (book PriceBook) Rows(buckets []Bucket) []PriceRow {
	names := map[string]bool{}
	for id := range tariffs {
		names[id] = false
	}
	for id := range book {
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
