package usage

import "testing"

func TestWorkspaceKeyMatchesLocalCWD(t *testing.T) {
	p := Parser{Salt: "local"}
	for _, tt := range []struct{ uri, cwd string }{
		{`["file:///work/acme/"]`, "/work/acme"},
		{`["file://localhost/work/a%20b%23c%2Bd"]`, "/work/a b#c+d"},
		{`["file:///work/%E9%A1%B9%E7%9B%AE"]`, "/work/项目"},
		{`["file:///D%3A/Code/One"]`, `d:\code\One`},
		{`["file:///c:/Users/Alice/Repo/"]`, `C:\Users\Alice\Repo`},
	} {
		if got, want := WorkspaceProject(p.Salt, tt.uri), p.project(tt.cwd); got != want || got.ID == "" {
			t.Fatal(tt, got, want)
		}
	}
	if WorkspaceProject(p.Salt, `["file:///work/acme"]`).ID == p.project("/another/acme").ID {
		t.Fatal("merged by basename")
	}
	for _, raw := range []string{"", "null", "[]", "[1]", `[""]`, `["file:///a","file:///b"]`,
		`["ssh://host/project"]`, `["file://remote/share/project"]`, `["file:folder"]`,
		`["file:////server/share"]`, `["file:///tmp/../Private"]`, `["file:///tmp/%00hidden"]`,
		`["file:///tmp/%f0"]`, `["file:///tmp/project?x=2"]`, `["file:///tmp/project#x"]`, `["file:///"]`} {
		if got := WorkspaceProject(p.Salt, raw); got != (Project{}) {
			t.Fatal("untrusted or ambiguous workspace", raw, got)
		}
	}
}
