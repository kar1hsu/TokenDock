package desktop

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/monitor"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestUnitPrecisionAndCostHints(t *testing.T) {
	for _, n := range []int64{0, 1, 10, 125, 400, 10000, 1_000_000_000} {
		if got, ok := parseUnit(unitText(n)); !ok || got != n {
			t.Fatal(n, got, ok)
		}
	}
	for _, text := range []string{"", ".", "-1", "1.", "1e3", "1.1111", "1.1.2", "NaN", "1000000.001", "2,500"} {
		if _, ok := parseUnit(text); ok {
			t.Fatalf("accepted %q", text)
		}
	}
	r := usage.Estimate{Excluded: 1}
	if costText(r) != "不计价" || !strings.Contains(costHint(r), "自动审批") {
		t.Fatal(costHint(r))
	}
	total := r.Plus(usage.Estimate{Fast: 1, Custom: 1, Priced: 1, FastExtra: 1_000_000_000, Input: 2_000_000_000})
	if costText(total) != "$2.00" || !strings.Contains(costHint(total), "已含加价 $1.00") || !strings.Contains(costHint(total), "自定义") || !strings.Contains(costHint(total), "1 / 1") {
		t.Fatal(costHint(total))
	}
}

func TestLocalPricingDialog(t *testing.T) {
	now := time.Date(2026, 12, 18, 11, 30, 0, 0, time.Local)
	d := demo(now)
	const id = "gpt-6.3-astra"
	r := usage.Record{Tool: usage.Codex, Model: id, Fast: true, At: now.UnixMilli(), Counts: usage.Counts{Input: 100000, Read: 88000, Output: 3000}}
	d.Rows = append(d.Rows, r.Bucket(now))
	v := newView()
	var commands []monitor.Command
	v.send = func(cmd monitor.Command) bool { commands = append(commands, cmd); return true }
	v.apply(d)
	v.navigate(models)
	tt := ui.NewTester(v.main, 1040, 712)
	tap(t, tt, "模型定价")
	tt.MoveTo(ui.Point{})
	tt.SetScale(2)
	tt.Frame()
	snapshot(t, "pricing", tt.Image())
	tt.SetScale(1)
	tt.Frame()
	tap(t, tt, "搜索模型 ID")
	tt.Type("GPT-6.3")
	tt.Frame()
	if _, ok := tt.Find("编辑定价 gpt-5"); ok {
		t.Fatal("search did not filter")
	}
	tap(t, tt, "编辑定价 "+id)
	snapshot(t, "pricing-edit", tt.Image())
	tap(t, tt, "输入单价")
	next := *d
	next.RateTime = d.Time.Add(time.Minute)
	v.apply(&next)
	tt.Frame()
	if !tt.Focused("输入单价") {
		t.Fatal("refresh interrupted an edit")
	}
	tap(t, tt, "保存定价")
	want := monitor.Command{Action: monitor.SetPrice, Model: id, Price: usage.Prices{Input: 8000, Output: 40000, Read: 400, Write: 10000}}
	if len(commands) != 1 || commands[0] != want {
		t.Fatal(commands)
	}
	updated := next
	updated.Prices = usage.PriceBook{id: want.Price}
	v.apply(&updated)
	tt.Frame()
	clicks(t, tt, "编辑定价 "+id, "移除自定义定价")
	if len(commands) != 2 || commands[1].Action != monitor.ResetPrice || commands[1].Model != id {
		t.Fatal(commands)
	}
	clicks(t, tt, "新增定价", "模型 ID")
	tt.Type(usage.AutoReviewModel)
	tap(t, tt, "保存定价")
	if len(commands) != 2 || !tt.HasText("请输入有效的模型 ID，Codex 自动审批不参与计价。") {
		t.Fatal(tt.Texts())
	}
	clicks(t, tt, "取消", "新增定价", "模型 ID")
	tt.Type("test-llm")
	for i, val := range []string{"1", "5", "0.125", "0"} {
		tap(t, tt, priceColumns[i]+"单价")
		tt.Type(val)
	}
	clicks(t, tt, "保存定价", "完成")
	want = monitor.Command{Action: monitor.SetPrice, Model: "test-llm", Price: usage.Prices{Input: 1000, Output: 5000, Read: 125}}
	if len(commands) != 3 || commands[2] != want {
		t.Fatal(commands)
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Fatal(u)
	}
}
