package desktop

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func TestSystemApprovalSummary(t *testing.T) {
	now := time.Date(2026, 12, 14, 15, 45, 30, 0, time.Local)
	d := demo(now)
	p := usage.Project{ID: "studio", Name: "Studio"}
	main := usage.Record{Tool: usage.Codex, At: now.UnixMilli(), Model: "gpt-5.3-codex", Project: p, Counts: usage.Counts{Input: 119980, Output: 20}}
	other := usage.Record{Tool: usage.Gravity, At: now.UnixMilli(), Model: "gemini-3-pro", Project: p, Counts: usage.Counts{Input: 39980, Output: 20}}
	review := usage.Record{Tool: usage.Codex, At: now.UnixMilli(), Model: usage.AutoReviewModel, Project: p, Counts: usage.Counts{Input: 9000, Output: 1000, Read: 7200}}
	d.Rows = []usage.Bucket{main.Bucket(now), other.Bucket(now), review.Bucket(now), review.Bucket(now.AddDate(0, 0, -3))}
	d.Recent = []usage.Sample{{Record: review, MessageTokens: 999, GenerationMS: 1000}}
	if o := options(d); slices.Contains(o.models, usage.AutoReviewModel) || len(o.models) != 3 {
		t.Fatal("approval leaked into filters", o.models)
	}
	for _, width := range []int{880, 1040} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			v := newView()
			v.apply(d)
			v.navigate(models)
			tt := ui.NewTesterWith(v.main, float32(width), 610, ui.TesterOptions{Dark: width == 880})
			if tt.HasText(usage.AutoReviewModel) || !tt.HasText("系统后台") || !tt.HasText("用户合计") || !tt.HasText("160,000") ||
				!tt.HasText("75%") || !tt.HasText("10,000 tok") || !tt.HasText("2 个模型     ·     生成速度与今日累计用量") {
				t.Fatal(tt.Texts())
			}
			if _, ok := tt.Find("展开 " + usage.AutoReviewModel); ok {
				t.Fatal("system work became a model row")
			}
			tap(t, tt, "展开系统后台")
			if !tt.HasText(usage.AutoReviewModel) || !tt.HasText("170,000") || !tt.HasText("80%") || !tt.HasText("9,000") || !tt.HasText("1,000") {
				t.Fatal(tt.Texts())
			}
			snapshot(t, fmt.Sprintf("approval-%d", width), tt.Image())
			tap(t, tt, "近 7 天")
			if !tt.HasText("20,000 tok") || !tt.HasText("180,000") || !tt.HasText("160,000") {
				t.Fatal("wrong history or lost disclosure", tt.Texts())
			}
			update := *d
			update.Rows = slices.Clone(d.Rows)
			update.Rows[2].Input++
			v.apply(&update)
			tt.Frame()
			if !tt.HasText("180,001") || !tt.HasText("160,000") {
				t.Fatal("stale system totals", tt.Texts())
			}
			clicks(t, tt, "收起系统后台", "筛选", "筛选工具", "Antigravity", "应用筛选")
			if tt.HasText("系统后台") || !tt.HasText("40,000") {
				t.Fatal("filter leaked approval usage", tt.Texts())
			}
			clicks(t, tt, "项目统计", "今日")
			if !tt.HasText("160,000") || tt.HasText("系统后台") || tt.HasText("170,001") {
				t.Fatal(tt.Texts())
			}
			clicks(t, tt, "模型分析", "重置", "实时")
			only := *d
			only.Rows = d.Rows[2:]
			v.apply(&only)
			tt.Frame()
			tap(t, tt, "展开系统后台")
			if !tt.HasText("10,000 tok") || !tt.HasText("当前范围仅有系统后台用量") || tt.HasText("用户合计") {
				t.Fatal(tt.Texts())
			}
			if u := tt.Untracked(); len(u) != 0 {
				t.Fatal(u)
			}
		})
	}
}

func TestApprovalExclusionAcrossTrayScopes(t *testing.T) {
	now := time.Date(2026, 12, 14, 15, 45, 30, 0, time.Local)
	d := demo(now)
	var b usage.ActivityBuilder
	user := usage.Record{Tool: usage.Codex, Model: "gpt-5.3-codex", At: now.UnixMilli(), Counts: usage.Counts{Input: 900, Output: 101}}
	check := usage.Record{Tool: usage.Codex, Model: usage.AutoReviewModel, At: now.UnixMilli(), Counts: usage.Counts{Input: 8000, Output: 77}}
	b.Add("s", usage.Boundary{Turn: "q"}, usage.Sample{Record: user, GenerationMS: 2000})
	b.Add("bg", usage.Boundary{Turn: "a", RootSession: "s", RootTurn: "q"}, usage.Sample{Record: check})
	d.Activity = b.Build()
	d.Rows = []usage.Bucket{user.Bucket(now), check.Bucket(now)}
	d.Recent = nil
	v := newView()
	v.apply(d)
	v.navigate(overview)
	main := ui.NewTester(v.main, 880, 610)
	tray := ui.NewTester(v.panel, popW, popH)
	for _, scope := range []usage.Scope{usage.Latest, usage.Conversation, usage.Global} {
		tap(t, main, scopeNames[scope])
		tray.Frame()
		bar, tip := scopedTrayText(d, usage.Focus{Scope: scope})
		if bar.total != "1K" || bar.generated != "50" || !strings.Contains(tip, "系统后台另有 8,077 tok") || !main.HasText("1,001") || !tray.HasText("1,001") || tray.HasText("其中后台") || main.HasText("其中后台") {
			t.Fatal(scope, bar, tip, main.Texts(), tray.Texts())
		}
	}
	tap(t, main, "用量趋势")
	if !main.HasText("1,001") || today(d).Total() != 1001 || today(d).System.Total() != 8077 {
		t.Fatal(main.Texts())
	}
	only := *d
	b.Forget(usage.Codex, "s", "q")
	only.Activity = b.Build()
	only.Rows = d.Rows[1:]
	v.apply(&only)
	main.Frame()
	tray.Frame()
	if !main.HasText("当前范围仅有系统后台用量") || !tray.HasText("暂无用户问答") {
		t.Fatal("approvals alone should not suggest broken sources", main.Texts(), tray.Texts())
	}
	tap(t, main, "用量总览")
	if bar, _ := scopedTrayText(&only, usage.Focus{}); bar != (menuSpeed{}) || !main.HasText("暂无用户问答") {
		t.Fatal("approval replaced the latest reply", bar, main.Texts())
	}
}

func TestSystemSummaryStaysVisibleOnRefresh(t *testing.T) {
	d := longReport()
	review := usage.Record{Tool: usage.Codex, Model: usage.AutoReviewModel, Counts: usage.Counts{Input: 260000, Output: 200}}
	d.Rows = append(d.Rows, review.Bucket(d.Time))
	v := newView()
	v.apply(d)
	v.navigate(models)
	tt := ui.NewTester(v.main, 880, 610)
	tt.Scroll(ui.Point{X: 440, Y: 390}, 0, 3000)
	tap(t, tt, "展开系统后台")
	tt.Frame()
	card := checkScrollClearance(t, tt, "模型列表", "收起系统后台")
	detail, ok := tt.Find("系统后台明细")
	if !ok || detail.Y+detail.H > card.Y+card.H+1 || detail.Y < card.Y {
		t.Fatalf("approval disclosure outside scroll area: %+v in %+v", detail, card)
	}
	next := *d
	next.Rows = slices.Clone(d.Rows)
	next.Rows[len(d.Rows)-1].Input++
	v.apply(&next)
	tt.Frame()
	clicks(t, tt, "用量趋势", "模型分析")
	if !tt.HasText("260,201 tok") || rowY(t, tt, "系统后台明细") != detail.Y || !tt.HasText(usage.AutoReviewModel) {
		t.Fatal("lost the subtotal or scroll position", tt.Texts())
	}
}
