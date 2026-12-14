package usage

import (
	"encoding/json"
	"net/url"
	"path"
	"runtime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// WorkspaceProject resolves a single local Antigravity workspace to the
// same key as a Codex/Claude cwd. Never visit the directory or fall back
// to a basename, project title or the first of several possible roots.
func WorkspaceProject(salt, uris string) Project {
	var roots []string
	if len(uris) > 65536 || !utf8.ValidString(uris) || json.Unmarshal([]byte(uris), &roots) != nil || len(roots) != 1 {
		return Project{}
	}
	u, err := url.Parse(roots[0])
	if err != nil || u.Scheme != "file" || u.Opaque != "" || u.User != nil ||
		(u.Host != "" && !strings.EqualFold(u.Host, "localhost")) ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return Project{}
	}
	dir := u.Path
	if !utf8.ValidString(dir) || strings.ContainsAny(dir, `\`) || strings.IndexFunc(dir, unicode.IsControl) >= 0 ||
		!strings.HasPrefix(dir, "/") || strings.HasPrefix(dir, "//") || strings.Contains("/"+dir+"/", "/../") {
		return Project{}
	}
	// file:///C:/... is a drive path even when inspecting Windows
	// exports on macOS. Preserve the host's existing cwd normalization.
	if len(dir) >= 4 && dir[2:4] == ":/" && ('A' <= dir[1] && dir[1] <= 'Z' || 'a' <= dir[1] && dir[1] <= 'z') {
		dir = dir[1:]
	}
	project := (&Parser{Salt: salt}).project(dir)
	if project.Name == "" {
		return Project{}
	}
	return project
}

// Logs can be moved between machines. Recognise drive and UNC paths
// independent of the host OS while keeping native Windows digests stable.
func projectPath(cwd string) (string, bool) {
	if cwd == "" || len(cwd) > 32768 || strings.TrimSpace(cwd) == "" {
		return "", false
	}
	windows := runtime.GOOS == "windows" || strings.HasPrefix(cwd, `\\`) ||
		len(cwd) >= 3 && ((cwd[0] >= 'A' && cwd[0] <= 'Z') || (cwd[0] >= 'a' && cwd[0] <= 'z')) &&
			cwd[1] == ':' && (cwd[2] == '/' || cwd[2] == '\\')
	if windows {
		cwd = strings.ReplaceAll(cwd, `\`, "/")
		if strings.HasPrefix(cwd, "//") {
			return "/" + path.Clean(cwd), true
		}
	}
	return path.Clean(cwd), windows
}

func (p *Parser) project(cwd string) Project {
	dir, windows := projectPath(cwd)
	if dir == "" {
		return Project{}
	}
	name := safeLabel(path.Base(dir), 96)
	if name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		name = ""
	}
	if windows {
		dir = strings.ToLower(strings.ReplaceAll(dir, "/", `\`))
	}
	return Project{Digest(p.Salt, "project", dir), name}
}

// Only a salted key and a display label leave the parser. The first
// directory anchors a session even if a later command changes its cwd.
type SessionOrigin struct {
	Project
	Relocated bool
}

func (p *Parser) setOrigin(cwd string, relocated bool) {
	if cwd == "" || p.Cursor.Session == "" || (p.Cursor.HasOrigin && !relocated) {
		return
	}
	project := p.project(cwd)
	if project.ID == "" {
		return
	}
	if p.Tool == Codex {
		// Codex Desktop creates a dated subdirectory for each loose chat.
		// Keep unrelated Documents folders and real repositories separate.
		dir, _ := projectPath(cwd)
		day := path.Dir(dir)
		root := path.Dir(day)
		if strings.EqualFold(path.Base(root), "Codex") &&
			strings.EqualFold(path.Base(path.Dir(root)), "Documents") {
			if _, err := time.Parse(time.DateOnly, path.Base(day)); err == nil {
				project = Project{Digest(p.Salt, "codex-chat", p.project(root).ID), "Codex 聊天"}
			}
		}
	}
	p.Origin = &SessionOrigin{Project: project, Relocated: relocated}
	p.Cursor.HasOrigin = true
}
