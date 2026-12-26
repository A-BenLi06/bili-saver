package media

import (
	"bili-saver/internal/store"
	"os"
	"path/filepath"
	"testing"
)

func TestScopedRebuild(t *testing.T) {
	b, st, root := setupBridge(t, "movie")
	libs, err := st.ListMediaLibraries()
	if err != nil || len(libs) != 1 {
		t.Fatal(libs, err)
	}
	other := filepath.Join(t.TempDir(), "other")
	if _, err = st.UpsertMediaLibrary(&store.MediaLibrary{Name: "other", RootPath: other, Enabled: true, Layout: "movie", LinkMode: "copy"}); err != nil {
		t.Fatal(err)
	}
	res, err := b.RebuildLibrary(libs[0].ID)
	if err != nil || len(res.Errors) > 0 || len(outputFiles(t, root, ".mp4")) != 1 {
		t.Fatal(res, err)
	}
	if _, err := os.Stat(other); !os.IsNotExist(err) {
		t.Fatal("other library touched", err)
	}
}
