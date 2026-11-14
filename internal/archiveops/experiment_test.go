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
