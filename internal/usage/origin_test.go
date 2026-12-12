package usage

import (
	"runtime"
	"slices"
	"testing"
)

func TestProjectDirectoryIdentity(t *testing.T) {
	p := Parser{Tool: Codex, Salt: "local", Cursor: Cursor{Session: "s"}}
	if a, b := p.project(`D:\Work\Tools\`), p.project("d:/work/tools"); a.ID != b.ID || a.Name != "Tools" || b.Name != "tools" {
		t.Fatal("Windows drive, separator or case variation created another project")
	}
	if p.project("/work/Tools/").ID == p.project("/demo/Tools").ID {
		t.Fatal("merged unrelated folders sharing a basename")
	}
	if runtime.GOOS != "windows" && p.project("/work/Tools").ID == p.project("/work/tools").ID {
		t.Fatal("case folded Unix directories")
	}
	home := func(dir string) Project {
		p.Cursor.HasOrigin = false
		p.Origin = nil
		p.setOrigin(dir, false)
		if p.Origin == nil {
			t.Fatal("missing origin")
		}
		return p.Origin.Project
	}
	first := home("/user/Documents/Codex/2026-11-02/demo")
	if first.Name != "Codex 聊天" || first != home("/user/Documents/Codex/2026-12-12/loose/") || first == home("/other/Documents/Codex/2026-12-12/loose") {
		t.Fatal("loose chat grouping")
	}
	if home(`D:\User\Documents\Codex\2026-11-01\chat`) != home("d:/user/documents/codex/2026-11-02/other") {
		t.Fatal("Windows loose chat grouping")
	}
	for _, dir := range []string{"/work/Codex/2026-12-12/app", "/user/Documents/Codex/2026-12-12/lib/app", "/user/Documents/Codex/topic/app"} {
		if home(dir).Name != "app" {
			t.Fatal("real repository treated as a loose chat")
		}
	}
}

func TestFirstProjectAndPerAnswerModelsSurviveCorrections(t *testing.T) {
	var b ActivityBuilder
	add := func(at int64, turn, model, project string) {
		b.Add("s", Boundary{Turn: turn}, Sample{Record: Record{Tool: Codex, At: at, Model: model, Project: Project{project, project}, Counts: Counts{Input: 1}}})
	}
	add(30, "q2", "beta", "other")
	add(20, "q1", "alpha", "first")
	add(19, "q1", "未知模型", "unknown")
	add(28, "q2", "beta", "other")
	add(29, "q2", "alpha", "other")
	a := b.Build()
	s := a.Sessions[0]
	if s.Home.Name != "first" || s.Questions != 2 || !slices.Equal(s.Answers[0].Models, []string{"alpha", "beta"}) || !slices.Equal(s.Answers[1].Models, []string{"alpha"}) {
		t.Fatal("fallback grouping relied on insertion order", s)
	}
	b.Forget(Codex, "s", "q1")
	b.Forget(Codex, "s", "q2")
	add(31, "q2", "gamma", "corrected")
	if got := b.Build().Sessions[0]; got.Home.Name != "corrected" || len(got.Answers[0].Models) != 1 || got.Answers[0].Models[0] != "gamma" || s.Home.Name != "first" || len(s.Answers[0].Models) != 2 {
		t.Fatal("stale group or model after correction")
	}
}
