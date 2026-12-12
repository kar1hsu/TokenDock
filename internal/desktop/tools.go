package desktop

import (
	"embed"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

func toolColor(t usage.Tool) s.Color {
	switch t {
	case usage.Codex:
		return pair("#3679EC", "#6CA7FF")
	case usage.Claude:
		return pair("#D97353", "#F1916E")
	default:
		return pair("#339C86", "#52CAAC")
	}
}

// The same light artwork is used on both desktops, including CLI-only installs.
//
//go:embed icons/codex.png icons/claude.png icons/antigravity.png
var toolPNGs embed.FS

// Decode once and share the small bitmaps across rows, windows and the tray.
var toolIcons = loadToolIcons()

func loadToolIcons() map[usage.Tool]*ui.Bitmap {
	icons := make(map[usage.Tool]*ui.Bitmap, len(usage.Tools))
	for _, tool := range usage.Tools {
		data, err := toolPNGs.ReadFile("icons/" + string(tool) + ".png")
		if err != nil {
			panic(err)
		}
		icon, err := ui.DecodeBitmapScaled(data, 128)
		if err != nil {
			panic(err)
		}
		icons[tool] = icon
	}
	return icons
}

func toolIcon(t usage.Tool, size int) {
	ui.Image(toolIcons[t]).Style(s.Width(size), s.Height(size), s.NoShrink(true))
}
