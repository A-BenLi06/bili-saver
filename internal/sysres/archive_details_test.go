package sysres

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchiveDetails(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"media/BV/cover.jpg": "covers", "media/BV/p1/video.m4s.part": "unfinished",
		"media/BV/p1/video.mp4": "video", "media/BV/subs/1.bcc.json": "subtitles",
		"media/BV/danmaku_raw/1-seg-1.proto": "danmaku", "derived/BV/danmaku/1/full.xml": "danmaku",
		"derived/BV/card.png": "cards", "derived/.cache/avatar-9.jpg": "cache",
		"media/user-avatars/u.png": "accounts", "raw/objects/snapshot.json.gz": "raw",
		"derived/测试,示例": "derived", "bili-saver.db-wal": "database",
	}
	for i := 0; i < 10; i++ {
		files[fmt.Sprintf("media/faces/%d.JPG", i)] = "faces"
	}
	for name := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		n := 1
		if strings.HasPrefix(name, "media/faces/") {
			n = int(filepath.Base(name)[0] - '0')
		}
		if err := os.WriteFile(path, make([]byte, n), 0644); err != nil {
			t.Fatal(err)
		}
	}
	s := scanArchiveSizes(dir)
	for _, groups := range []map[string]*FileGroup{s.Details.Categories, s.Details.Extensions} {
		var count, size uint64
		for _, g := range groups {
			count += g.Files
			size += g.Bytes
		}
		if count != s.Files || size != s.TotalBytes || count != uint64(len(files)) {
			t.Fatal(count, size, s)
		}
	}
	g := s.Details.Categories["faces"]
	if g.Files != 10 || g.Bytes != 45 || len(g.Largest) != 5 || g.Largest[4].Bytes != 5 || s.Details.Extensions[".jpg"].Files != 12 {
		t.Fatal(g)
	}
	b, err := json.Marshal(s)
	if err != nil || bytes.Contains(b, []byte("faces")) {
		t.Fatal("dashboard exposed paths", err)
	}
	var buf bytes.Buffer
	if err := ExportArchiveFiles(t.Context(), dir, &buf); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(rows) != len(files)+1 {
		t.Fatal(err, len(rows))
	}
	for _, row := range rows[1:] {
		if row[2] != files[row[0]] {
			t.Fatal(row)
		}
		delete(files, row[0])
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if ExportArchiveFiles(ctx, dir, &buf) != context.Canceled {
		t.Fatal("ignored cancellation")
	}
}

func TestLargeAvatarInventory(t *testing.T) {
	d := newDetails()
	for i := range 500001 {
		d.add("media/faces", "123.jpg", uint64(i))
	}
	for i := range 500 {
		d.add("derived", fmt.Sprintf("item.%d", i), 1)
	}
	g := d.Categories["faces"]
	if len(d.Extensions) > 129 || g.Files != 500001 || len(g.Largest) != 5 || g.Largest[0].Bytes != 500000 {
		t.Fatal(g, len(d.Extensions))
	}
}
