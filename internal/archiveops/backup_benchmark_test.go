package archiveops

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"bili-saver/internal/store"
)

func BenchmarkPrivateBackupFiles(b *testing.B) {
	for _, count := range []int{10, 100, 500} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			root := b.TempDir()
			if shared := os.Getenv("BILI_SAVER_BENCHMARK_ROOT"); shared != "" {
				root = filepath.Join(shared, fmt.Sprint(count))
				if err := os.MkdirAll(root, 0700); err != nil {
					b.Fatal(err)
				}
			}
			media := filepath.Join(root, "media")
			body := make([]byte, 4096)
			for i := range body {
				body[i] = byte(i)
			}
			if _, err := os.Stat(filepath.Join(root, "bili-saver.db")); os.IsNotExist(err) {
				st, err := store.Open(filepath.Join(root, "bili-saver.db"))
				if err != nil {
					b.Fatal(err)
				}
				if err := st.Close(); err != nil {
					b.Fatal(err)
				}
				if err := os.Mkdir(media, 0700); err != nil {
					b.Fatal(err)
				}
				for i := 0; i < count; i++ {
					if err := os.WriteFile(filepath.Join(media, fmt.Sprintf("%05d.bin", i)), body, 0600); err != nil {
						b.Fatal(err)
					}
				}
			} else if err != nil {
				b.Fatal(err)
			}
			output := b.TempDir()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				manifest, err := Backup(context.Background(), root, filepath.Join(output, fmt.Sprint(i)))
				if err != nil {
					b.Fatal(err)
				}
				if len(manifest.Files) != count+1 {
					b.Fatal("backup workload changed", len(manifest.Files))
				}
				var bytes int64
				for _, file := range manifest.Files {
					if file.Key != "bili-saver.db" {
						bytes += file.Size
					}
				}
				if bytes != int64(count*len(body)) {
					b.Fatal("backup bytes changed", bytes)
				}
			}
		})
	}
}

func BenchmarkBackupIO(b *testing.B) {
	for _, tc := range []struct {
		name        string
		count, size int
	}{{"Media", 4, 8 << 20}, {"ManyFiles", 96, 32 << 10}} {
		b.Run(tc.name, func(b *testing.B) {
			root, parent := b.TempDir(), b.TempDir()
			st, err := store.Open(filepath.Join(root, "bili-saver.db"))
			if err != nil {
				b.Fatal(err)
			}
			if err := st.Close(); err != nil {
				b.Fatal(err)
			}
			media := filepath.Join(root, "media")
			if err := os.Mkdir(media, 0700); err != nil {
				b.Fatal(err)
			}
			payload := bytes.Repeat([]byte{47}, tc.size)
			for i := range tc.count {
				if err := os.WriteFile(filepath.Join(media, fmt.Sprintf("%d.bin", i)), payload, 0600); err != nil {
					b.Fatal(err)
				}
			}
			dest := filepath.Join(parent, "backup")
			b.ReportAllocs()
			b.SetBytes(int64(tc.count) * int64(tc.size))
			for b.Loop() {
				m, err := Backup(b.Context(), root, dest)
				if err != nil || len(m.Files) != tc.count+1 {
					b.Fatalf("backup: %v", err)
				}
				if err := os.RemoveAll(dest); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
