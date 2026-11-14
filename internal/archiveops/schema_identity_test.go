package archiveops

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"bili-saver/internal/assets"
	"bili-saver/internal/store"
)

func TestOfflineSchemaIdentityIsStrict(t *testing.T) {
	for _, raw := range []string{"22junk", "not-a-version", "-1", "1.5"} {
		t.Run(raw, func(t *testing.T) {
			root := fixture(t)
			st, err := store.Open(filepath.Join(root, "bili-saver.db"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := st.DB.Exec(`UPDATE schema_meta SET v=? WHERE k='schema'`, raw); err != nil {
				t.Fatal(err)
			}
			st.Close()
			before, _, err := assets.Digest(context.Background(), filepath.Join(root, "bili-saver.db"))
			if err != nil {
				t.Fatal(err)
			}
			if report, err := Check(context.Background(), root); err == nil {
				t.Errorf("check accepted malformed schema %q: %+v", raw, report)
			}
			destination := filepath.Join(t.TempDir(), "backup")
			if _, err := Backup(context.Background(), root, destination); err == nil {
				t.Errorf("backup accepted malformed schema %q", raw)
			}
			if _, err := os.Stat(destination); !os.IsNotExist(err) {
				t.Error("invalid database backup was published", err)
			}
			after, _, err := assets.Digest(context.Background(), filepath.Join(root, "bili-saver.db"))
			if err != nil || before != after {
				t.Fatal("invalid source was repaired or modified", err)
			}
		})
	}
}

func TestRestoreRejectsHashConsistentInvalidSchema(t *testing.T) {
	root := fixture(t)
	backup := filepath.Join(t.TempDir(), "backup")
	m, err := Backup(context.Background(), root, backup)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(backup, "bili-saver.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`UPDATE schema_meta SET v='22junk' WHERE k='schema'`); err != nil {
		t.Fatal(err)
	}
	st.Close()
	for i := range m.Files {
		if m.Files[i].Key == "bili-saver.db" {
			m.Files[i].SHA256, m.Files[i].Size, err = assets.Digest(context.Background(), filepath.Join(backup, "bili-saver.db"))
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	body, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backup, "manifest.json"), body, 0600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "restore")
	if err := Restore(context.Background(), backup, destination); err == nil {
		t.Fatal("hash-consistent invalid-schema backup was restored")
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatal("invalid restored archive published", err)
	}
}
