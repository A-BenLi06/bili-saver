package server

import (
	"bili-saver/internal/config"
	"bili-saver/internal/store"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestIndependentReviewDeleteDefaultLibraryRevision(t *testing.T) {
	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "archive.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	first := &store.MediaLibrary{Name: "first", RootPath: filepath.Join(root, "first"), Layout: "movie", LinkMode: "copy", Enabled: true}
	second := &store.MediaLibrary{Name: "second", RootPath: filepath.Join(root, "second"), Layout: "show", LinkMode: "hardlink", Enabled: true}
	for _, lib := range []*store.MediaLibrary{first, second} {
		if _, err = st.UpsertMediaLibrary(lib); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Defaults()
	cfg.DataDir = root
	cfg.Normalize()
	values, before, err := st.RuntimeSettings()
	if err != nil {
		t.Fatal(err)
	}
	if err = cfg.Prepare(values); err != nil {
		t.Fatal(err)
	}
	s := &Server{Deps: Deps{Cfg: cfg, St: st}}
	r := httptest.NewRequest("DELETE", "/api/v1/libraries/"+fmt.Sprint(first.ID), nil)
	r.SetPathValue("id", fmt.Sprint(first.ID))
	w := httptest.NewRecorder()
	s.handleDeleteLibrary(w, r)
	values, after, err := st.RuntimeSettings()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("delete_status=%d revision_before=%d revision_after=%d in_memory_layout=%s database_layout=%s", w.Code, before, after, cfg.View().Media.Layout, values["media.layout"])
	r = httptest.NewRequest("PATCH", "/api/v1/config", strings.NewReader(`{"media_layout":"movie"}`))
	r.Header.Set("If-Match", fmt.Sprintf(`"%d"`, before))
	w = httptest.NewRecorder()
	s.handlePatchConfig(w, r)
	changed, err := st.GetMediaLibrary(second.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("stale_patch_status=%d second_layout_after_patch=%s", w.Code, changed.Layout)
	if after == before || w.Code != 409 {
		t.Fatalf("library deletion bypassed the settings revision and allowed a stale patch")
	}
}
