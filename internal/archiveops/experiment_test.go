package archiveops

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRelocateRejectsOriginalOverlap(t *testing.T) {
	root := fixture(t)
	destination := filepath.Join(root, "nested")
	if err := Relocate(context.Background(), root, destination); err == nil {
		t.Fatal("relocation published inside its source archive")
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatal("rejected destination was created", err)
	}
	destination = filepath.Join(t.TempDir(), "sibling")
	if err := Relocate(context.Background(), root, destination); err != nil {
		t.Fatal("normal relocation failed", err)
	}
	if report, err := Check(context.Background(), destination); err != nil || len(report.Issues) != 0 {
		t.Fatal(report, err)
	}
	if _, err := os.Stat(filepath.Join(root, "bili-saver.db")); err != nil {
		t.Fatal("relocation removed the source", err)
	}
}

func TestBackupPreservesNestedPluginMedia(t *testing.T) {
	root := fixture(t)
	key := filepath.Join("plugins", "example", "media", "icon.bin")
	if err := os.MkdirAll(filepath.Dir(filepath.Join(root, key)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, key), []byte("plugin resource"), 0600); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := Backup(context.Background(), root, backup); err != nil {
		t.Fatal("legitimate plugin resource prevented backup", err)
	}
	destination := filepath.Join(t.TempDir(), "restored")
	if err := Restore(context.Background(), backup, destination); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(filepath.Join(destination, key)); err != nil || string(body) != "plugin resource" {
		t.Fatal("plugin resource changed", err)
	}
}

func TestBackupFileRejectsNonportableKeys(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"", ".", "../private", "media/../private", "/media/a", "C:/media/a", `media\a`, "media//a", "./media/a"} {
		if _, err := backupFile(root, key); err == nil {
			t.Errorf("accepted nonportable key %q", key)
		}
	}
}
