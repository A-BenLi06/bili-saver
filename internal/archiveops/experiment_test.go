package archiveops

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"bili-saver/internal/assets"
	"bili-saver/internal/config"
	"bili-saver/internal/store"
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

func TestRestoreSafetySurvivesRuntimeOverrides(t *testing.T) {
	for _, withConfig := range []bool{false, true} {
		t.Run(map[bool]string{false: "data-only", true: "config-aware"}[withConfig], func(t *testing.T) {
			root := fixture(t)
			st, err := store.Open(filepath.Join(root, "bili-saver.db"))
			if err != nil {
				t.Fatal(err)
			}
			values := map[string]json.RawMessage{}
			for _, key := range []string{"download.auto_download", "media.enabled", "teriteri.enabled", "plugins.enabled"} {
				values[key] = json.RawMessage("true")
			}
			if _, err := st.SaveRuntimeSettings(values, nil); err != nil {
				t.Fatal(err)
			}
			st.Close()
			backup := filepath.Join(t.TempDir(), "backup")
			if withConfig {
				cfg := config.Defaults()
				cfg.DataDir = root
				cfg.Normalize()
				_, err = BackupWithConfig(context.Background(), cfg, backup)
			} else {
				_, err = Backup(context.Background(), root, backup)
			}
			if err != nil {
				t.Fatal(err)
			}
			destination := filepath.Join(t.TempDir(), "restore")
			if err := Restore(context.Background(), backup, destination); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.LoadSnapshot(filepath.Join(destination, "config.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			st, err = store.Open(filepath.Join(destination, "bili-saver.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			settings, _, err := st.RuntimeSettings()
			if err != nil {
				t.Fatal(err)
			}
			if err := cfg.ApplyOverrides(settings); err != nil {
				t.Fatal(err)
			}
			if cfg.Plugins.Enabled || cfg.Teriteri.Enabled || cfg.Download.AutoDownload != withConfig || cfg.Media.Enabled != withConfig {
				t.Fatalf("unsafe effective settings: plugins=%v site=%v download=%v media=%v", cfg.Plugins.Enabled, cfg.Teriteri.Enabled, cfg.Download.AutoDownload, cfg.Media.Enabled)
			}
		})
	}
}

func TestBackupRejectsExternalPluginOverlap(t *testing.T) {
	root := fixture(t)
	cfg := config.Defaults()
	cfg.DataDir = root
	cfg.Plugins.Dir = t.TempDir()
	cfg.Normalize()
	destination := filepath.Join(cfg.Plugins.Dir, "backup")
	if _, err := BackupWithConfig(context.Background(), cfg, destination); err == nil {
		t.Fatal("backup included its own staging tree through external plugins")
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatal("rejected destination was published", err)
	}
}

func TestCheckDetectsForeignKeyDamageWithoutRepair(t *testing.T) {
	root := fixture(t)
	uri, err := store.DatabaseURL(filepath.Join(root, "bili-saver.db"))
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA foreign_keys=OFF; INSERT INTO video_tags(bvid,tag_id,created_at) VALUES('BVfixture',999,1)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	before, _, err := assets.Digest(context.Background(), filepath.Join(root, "bili-saver.db"))
	if err != nil {
		t.Fatal(err)
	}
	report, err := Check(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if report.DatabaseOK || len(report.Issues) == 0 {
		t.Fatalf("dangling tag was reported healthy: %+v", report)
	}
	after, _, err := assets.Digest(context.Background(), filepath.Join(root, "bili-saver.db"))
	if err != nil || before != after {
		t.Fatal("diagnostic modified the source", err)
	}
}

func TestManifestRequiresOneCompleteDocument(t *testing.T) {
	root := fixture(t)
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := Backup(context.Background(), root, backup); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(backup, "manifest.json")
	body, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"\n  \t", "\n{}", "\ngarbage"} {
		if err := os.WriteFile(p, append(append([]byte(nil), body...), suffix...), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := readManifest(backup)
		if (err == nil) != (suffix == "\n  \t") {
			t.Errorf("suffix %q: unexpected manifest parse result %v", suffix, err)
		}
	}
}

func TestCanceledRecoveryNeverPublishes(t *testing.T) {
	root := fixture(t)
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := Backup(context.Background(), root, backup); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, operation := range []string{"backup", "restore"} {
		destination := filepath.Join(t.TempDir(), operation)
		var err error
		if operation == "backup" {
			_, err = Backup(ctx, root, destination)
		} else {
			err = Restore(ctx, backup, destination)
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("%s returned %v", operation, err)
		}
		if _, err := os.Stat(destination); !os.IsNotExist(err) {
			t.Fatal("canceled operation published", operation, err)
		}
	}
	if _, err := Check(context.Background(), root); err != nil {
		t.Fatal("source became unusable", err)
	}
	if err := verifyBackup(context.Background(), backup, func() Manifest {
		m, err := readManifest(backup)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}()); err != nil {
		t.Fatal("backup became unusable", err)
	}
}

func TestMissingMediaIsDiagnosedWithoutOriginRepair(t *testing.T) {
	root := fixture(t)
	p := filepath.Join(root, "media", "BVfixture", "p1", "BVfixture-p1.mp4")
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	before, _, err := assets.Digest(context.Background(), filepath.Join(root, "bili-saver.db"))
	if err != nil {
		t.Fatal(err)
	}
	report, err := Check(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, issue := range report.Issues {
		if issue.Kind == "asset" || issue.Kind == "videos" {
			found = true
		}
		if issue.Kind == "snapshot" {
			t.Fatal("unrelated raw snapshot became unusable", issue)
		}
	}
	if !found {
		t.Fatal("missing media was reported healthy", report)
	}
	after, _, err := assets.Digest(context.Background(), filepath.Join(root, "bili-saver.db"))
	if err != nil || before != after {
		t.Fatal("origin changed", err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("diagnostic recreated media", err)
	}
}

func TestCorruptGzipIsDiagnosedWithoutRepair(t *testing.T) {
	root := fixture(t)
	p := filepath.Join(root, "raw", "fixture.json.gz")
	body, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	body[len(body)-8] ^= 0xff // Corrupt CRC, leaving the compressed payload intact.
	if err := os.WriteFile(p, body, 0600); err != nil {
		t.Fatal(err)
	}
	report, err := Check(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, issue := range report.Issues {
		found = found || issue.Kind == "snapshot"
	}
	if !found {
		t.Fatal("corrupted gzip reported healthy", report)
	}
	after, err := os.ReadFile(p)
	if err != nil || string(after) != string(body) {
		t.Fatal("diagnostic rewrote forensic snapshot bytes", err)
	}
}
