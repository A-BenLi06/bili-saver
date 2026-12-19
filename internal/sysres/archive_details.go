package sysres

import (
	"context"
	"encoding/csv"
	"io"
	"path/filepath"
	"strconv"
	"strings"
)

type ArchiveFile struct {
	Path  string `json:"path"`
	Bytes uint64 `json:"bytes"`
}

type FileGroup struct {
	Files   uint64        `json:"files"`
	Bytes   uint64        `json:"bytes"`
	Largest []ArchiveFile `json:"largest"`
}

type ArchiveDetails struct {
	Categories map[string]*FileGroup `json:"categories"`
	Extensions map[string]*FileGroup `json:"extensions"`
}

func newDetails() *ArchiveDetails {
	return &ArchiveDetails{make(map[string]*FileGroup), make(map[string]*FileGroup)}
}

func fileCategory(dir, name string) string {
	switch {
	case dir == "":
		return "database"
	case dir == "media/faces":
		return "faces"
	case dir == "media/avatars" || dir == "media/user-avatars":
		return "accounts"
	case dir == "raw" || strings.HasPrefix(dir, "raw/"):
		return "raw"
	case strings.HasSuffix(dir, "/danmaku_raw") || strings.Contains(dir, "/danmaku/"):
		return "danmaku"
	case strings.HasSuffix(dir, "/subs"):
		return "subtitles"
	case dir == "derived/.cache":
		return "cache"
	case dir == "derived" || strings.HasPrefix(dir, "derived/"):
		if name == "card.png" {
			return "cards"
		}
		return "derived"
	case name == "cover.jpg":
		return "covers"
	case strings.HasSuffix(name, ".part") || strings.HasSuffix(name, ".part.segs"):
		return "unfinished"
	case isVideoPayload(name):
		return "video"
	}
	switch filepath.Ext(name) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".avif":
		return "images"
	case ".flac", ".aac", ".mp3", ".m4a", ".wav", ".ogg":
		return "audio"
	case ".srt", ".ass", ".vtt":
		return "subtitles"
	}
	return "other"
}

func (d *ArchiveDetails) add(dir, name string, size uint64) {
	lower := strings.ToLower(name)
	ext := filepath.Ext(lower)
	// Bound cardinality even for arbitrary plugin-generated filenames.
	if len(ext) > 32 || (len(d.Extensions) >= 128 && d.Extensions[ext] == nil) {
		ext = "other"
	}
	addFile(d.Categories, fileCategory(dir, lower), dir, name, size)
	addFile(d.Extensions, ext, dir, name, size)
}

func addFile(groups map[string]*FileGroup, key, dir, name string, size uint64) {
	g := groups[key]
	if g == nil {
		g = &FileGroup{}
		groups[key] = g
	}
	g.Files++
	g.Bytes += size
	const limit = 5
	i := len(g.Largest)
	for i > 0 && g.Largest[i-1].Bytes < size {
		i--
	}
	if i >= limit {
		return
	}
	if dir != "" {
		name = dir + "/" + name
	}
	if len(g.Largest) < limit {
		g.Largest = append(g.Largest, ArchiveFile{})
	}
	copy(g.Largest[i+1:], g.Largest[i:])
	g.Largest[i] = ArchiveFile{name, size}
}

// ExportArchiveFiles streams a fresh inventory without retaining paths in the cache.
func ExportArchiveFiles(ctx context.Context, root string, out io.Writer) error {
	w := csv.NewWriter(out)
	if err := w.Write([]string{"path", "bytes", "category"}); err != nil {
		return err
	}
	var writeErr error
	result := walkArchive(root, nil, func(dir, name string, size uint64) bool {
		if ctx.Err() != nil {
			return false
		}
		path := name
		if dir != "" {
			path = dir + "/" + name
		}
		writeErr = w.Write([]string{path, strconv.FormatUint(size, 10), fileCategory(dir, strings.ToLower(name))})
		return writeErr == nil
	})
	if writeErr != nil {
		return writeErr
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if result.Partial {
		if err := w.Write([]string{"", "", "incomplete"}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}
