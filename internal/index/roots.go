package index

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/kar1hsu/TokenDock/internal/usage"
)

var ErrFolder = errors.New("unsupported local log directory")

// The convention is the user selects a single leaf log root, never a whole
// home directory. The three defaults for Antigravity are independent.
type Root struct {
	Path    string
	Tool    usage.Tool
	Variant string
}

func validFolder(tool usage.Tool, folder string) bool {
	if !filepath.IsAbs(folder) {
		return false
	}
	name := filepath.Base(folder)
	switch tool {
	case usage.Codex:
		return name == "sessions" || name == "archived_sessions"
	case usage.Claude:
		return name == "projects"
	case usage.Gravity:
		return name == "brain"
	}
	return false
}

func (s *Store) Roots(st Status) []Root {
	if !st.Enabled || !st.Authorized || !st.Tool.Valid() {
		return nil
	}
	var result []Root
	add := func(path string) {
		variant := ""
		if st.Tool == usage.Gravity {
			variant = filepath.Base(filepath.Dir(path))
		}
		result = append(result, Root{path, st.Tool, variant})
	}
	if st.Folder != "" {
		if validFolder(st.Tool, st.Folder) {
			add(st.Folder)
		}
		return result
	}
	switch st.Tool {
	case usage.Codex:
		add(filepath.Join(s.home, ".codex", "sessions"))
		add(filepath.Join(s.home, ".codex", "archived_sessions"))
	case usage.Claude:
		add(filepath.Join(s.home, ".claude", "projects"))
	case usage.Gravity:
		for _, v := range []string{"antigravity", "antigravity-ide", "antigravity-cli"} {
			add(filepath.Join(s.home, ".gemini", v, "brain"))
		}
	}
	return result
}

// Check the selection before opening it or installing a watch. Do not follow
// aliases into another client directory, even when it is on the same disk.
func checkDir(path string) error {
	if !filepath.IsAbs(path) || strings.HasPrefix(filepath.ToSlash(path), "//") {
		return ErrFolder
	}
	vol := filepath.VolumeName(path)
	cur := vol + string(filepath.Separator)
	for _, part := range strings.Split(strings.TrimPrefix(path, cur), string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !localEntry(cur, info) {
			return ErrFolder
		}
	}
	return nil
}
func (r Root) Available() bool { return checkDir(r.Path) == nil }

func (r Root) Allow(rel string, dir bool) bool {
	rel = filepath.ToSlash(rel)
	if rel == "." {
		return dir
	}
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		if part == "" || strings.HasPrefix(part, ".") && !(r.Tool == usage.Gravity && i == 1 && part == ".system_generated") {
			return false
		}
	}
	name := parts[len(parts)-1]
	switch r.Tool {
	case usage.Codex:
		if dir {
			return len(parts) <= 3
		}
		return strings.HasPrefix(name, "rollout-") && (strings.HasSuffix(name, ".jsonl") || strings.HasSuffix(name, ".jsonl.zst"))
	case usage.Claude:
		if dir {
			// Clients store subagents either immediately in the project
			// or one level below it in a directory named for a session.
			return len(parts) <= 2 || len(parts) == 3 && name == "subagents"
		}
		if !strings.HasSuffix(name, ".jsonl") {
			return false
		}
		switch strings.ToLower(name) {
		case "auth.jsonl", "history.jsonl", "credentials.jsonl", "settings.jsonl", "config.jsonl":
			return false
		}
		return len(parts) == 2 || (len(parts) == 3 || len(parts) == 4) && parts[len(parts)-2] == "subagents" && strings.HasPrefix(name, "agent-")
	case usage.Gravity:
		if len(parts) > 4 || len(parts) > 1 && parts[1] != ".system_generated" || len(parts) > 2 && parts[2] != "logs" {
			return false
		}
		if dir {
			return len(parts) < 4
		}
		return len(parts) == 4 && (name == "transcript.jsonl" || name == "transcript_full.jsonl")
	}
	return false
}

type candidate struct {
	root             Root
	rel, id, session string
	info             fs.FileInfo
}

func listRoot(ctx context.Context, r Root, salt string) ([]candidate, error) {
	if err := checkDir(r.Path); err != nil {
		return nil, err
	}
	var result []candidate
	err := filepath.WalkDir(r.Path, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(r.Path, path)
		if err != nil {
			return err
		}
		if !r.Allow(rel, d.IsDir()) || d.Type()&fs.ModeSymlink != 0 {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !localEntry(path, info) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		key := strings.TrimSuffix(strings.TrimSuffix(d.Name(), ".zst"), ".jsonl")
		if r.Tool == usage.Gravity {
			key = r.Variant + "/" + strings.Split(filepath.ToSlash(rel), "/")[0]
		}
		result = append(result, candidate{r, rel, usage.Digest(salt, path), usage.Digest(salt, string(r.Tool), key), info})
		return nil
	})
	return result, err
}
