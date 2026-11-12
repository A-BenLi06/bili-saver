package plugin

import (
	"bili-saver/internal/store"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func writeHelperManifest(t *testing.T, b *Bus, id, version, mode string) {
	t.Helper()
	dir := filepath.Join(b.dir, id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	text := fmt.Sprintf("id: %s\nversion: %s\nentry: [%s]\nevents: [video.downloaded]\ntimeout_sec: 30\nenv:\n  BILI_SAVER_TEST_PLUGIN: '1'\n  BILI_SAVER_TEST_PLUGIN_MODE: %s\n", id, strconv.Quote(version), strconv.Quote(os.Args[0]), strconv.Quote(mode))
	if err := os.WriteFile(filepath.Join(dir, "manifest.yaml"), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}
func TestLoadedManifestCreatesDurableSubscriptionAndReplayIsIdempotent(t *testing.T) {
	b, st, _ := helperBus(t, 1, nil)
	writeHelperManifest(t, b, "helper-0", "1", "")
	if err := b.Reload(); err != nil {
		t.Fatal(err)
	}
	event, err := st.EnqueueEvent(EventVideoDownloaded, map[string]any{"bvid": "BVLoaded"})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := st.PendingDeliveries(store.Now(), 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range entries {
		if d.Target != "plugin:helper-0" {
			continue
		}
		for i := 0; i < 2; i++ {
			if err = b.Deliver("helper-0", d.ID, event, EventVideoDownloaded, map[string]any{"bvid": "BVLoaded"}); err != nil {
				t.Fatal(err)
			}
		}
		summaries, err := st.ListSummaries("BVLoaded")
		if err != nil || len(summaries) != 1 {
			t.Fatal("real manifest delivery duplicated or lost", len(summaries), err)
		}
		return
	}
	t.Fatal("loaded manifest never created a durable plugin target")
}
func TestReloadRegistryFailurePreservesLastGoodSnapshot(t *testing.T) {
	b, st, _ := helperBus(t, 1, nil)
	writeHelperManifest(t, b, "helper-0", "1", "")
	if err := b.Reload(); err != nil {
		t.Fatal(err)
	}
	writeHelperManifest(t, b, "aaa", "1", "")
	writeHelperManifest(t, b, "helper-0", "2", "")
	if _, err := st.DB.Exec(`CREATE TRIGGER reject_registry BEFORE UPDATE ON plugins WHEN new.version='2' BEGIN SELECT RAISE(FAIL,'registry failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := b.Reload(); err == nil {
		t.Fatal("registry persistence failure hidden")
	}
	rows, _ := st.ListPlugins()
	loaded := b.Manifests()
	if len(rows) != 1 || len(loaded) != 1 || rows[0].Version != "1" || loaded[0].Version != "1" {
		t.Fatal("partial registry published", rows, loaded)
	}
}
func TestZeroExitDoesNotHideProtocolFailures(t *testing.T) {
	for _, mode := range []string{"invalid-json", "invalid-operation"} {
		t.Run(mode, func(t *testing.T) {
			b, st, _ := helperBus(t, 1, nil)
			writeHelperManifest(t, b, "helper-0", "1", mode)
			if err := b.Reload(); err != nil {
				t.Fatal(err)
			}
			b.Emit(EventVideoDownloaded, map[string]any{"bvid": "BVinvalid"})
			runs, err := st.ListPluginRuns()
			if err != nil || len(runs) != 1 || runs[0].Ok || runs[0].Error == "" {
				t.Fatal("zero-exit failure reported successful", runs, err)
			}
		})
	}
}
func TestEnvironmentRequiresExplicitSecretForwarding(t *testing.T) {
	parent := []string{"PATH=runtime", "BILI_SAVER_ADMIN_TOKEN=private", "PLUGIN_PROVIDER_KEY=private-provider", "CUSTOM_SETTING=private-setting"}
	env := strings.Join(pluginEnvironment(parent, nil, nil), "\n")
	if strings.Contains(env, "private") || !strings.Contains(env, "PATH=runtime") {
		t.Fatal("ambient secrets inherited", env)
	}
	env = strings.Join(pluginEnvironment(parent, []string{"PLUGIN_PROVIDER_KEY"}, map[string]string{"CUSTOM_SETTING": "explicit"}), "\n")
	if !strings.Contains(env, "PLUGIN_PROVIDER_KEY=private-provider") || !strings.Contains(env, "CUSTOM_SETTING=explicit") || strings.Contains(env, "BILI_SAVER_ADMIN_TOKEN") {
		t.Fatal("explicit environment policy broken")
	}
}
func TestManifestRejectsPathIdentityAndUnknownFields(t *testing.T) {
	for _, text := range []string{"id: ../escape\nentry: [python]", "id: valid\nentry: [python]\nmisspelled_timeout: 3", "id: valid\nentry: [python]\n---\nid: ignored", "id: valid\nentry: [python]\nenv: {'INVALID=NAME': value}"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "manifest.yaml"), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadManifest(dir); err == nil {
			t.Fatal("invalid manifest accepted")
		}
	}
}

func TestReloadPreservesUserChoicesAndRejectsIncompleteScans(t *testing.T) {
	b, st, _ := helperBus(t, 1, nil)
	writeHelperManifest(t, b, "helper-0", "1", "")
	if err := b.Reload(); err != nil {
		t.Fatal(err)
	}
	if err := st.SetPluginEnabled("helper-0", false); err != nil {
		t.Fatal(err)
	}
	if err := st.SetPluginConfig("helper-0", `{"model":"user-choice"}`); err != nil {
		t.Fatal(err)
	}
	writeHelperManifest(t, b, "helper-0", "2", "")
	if err := b.Reload(); err != nil {
		t.Fatal(err)
	}
	rows, err := st.ListPlugins()
	if err != nil || len(rows) != 1 || rows[0].Enabled || rows[0].ConfigJSON != `{"model":"user-choice"}` || rows[0].Version != "2" {
		t.Fatal("reload overwrote user configuration", rows, err)
	}
	if err := os.WriteFile(filepath.Join(b.dir, "helper-0", "manifest.yaml"), []byte("entry: [missing-id]"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := b.Reload(); err == nil {
		t.Fatal("invalid scan accepted")
	}
	loaded := b.Manifests()
	if len(loaded) != 1 || loaded[0].Version != "2" {
		t.Fatal("incomplete scan discarded the working snapshot")
	}
}
