package jobs

import (
	"path/filepath"
	"slices"
	"strings"

	"crucible/internal/manifest"
)

// MediaExtensions is shared by desktop pickers and browser uploads.
func MediaExtensions(kind string) []string {
	switch kind {
	case manifest.TypeAudio:
		return []string{"wav", "mp3", "m4a", "aac", "flac", "ogg", "opus"}
	case manifest.TypeVideo:
		return []string{"mp4", "mov", "mkv", "webm", "avi", "webp", "gif"}
	default:
		return []string{"png", "jpeg", "jpg", "webp"}
	}
}

func AcceptsMedia(kind, path string) bool {
	return slices.Contains(MediaExtensions(kind), strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."))
}
