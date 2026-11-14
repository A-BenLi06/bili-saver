package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"bili-saver/internal/store"
)

func TestEmptyOnceSourceStopsWatching(t *testing.T) {
	for _, mode := range []string{"once", "interval", "once-write-failure"} {
		t.Run(mode, func(t *testing.T) {
			a := newTestApp(t)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/x/v3/fav/resource/list" {
					t.Error("unexpected endpoint", r.URL.Path)
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"code":0,"data":{"info":{"title":"empty fixture"},"has_more":false,"medias":[]}}`))
			}))
			defer upstream.Close()
			a.API.SetBase(upstream.URL, upstream.URL)
			syncMode := mode
			if mode == "once-write-failure" {
				syncMode = "once"
			}
			src := &store.Source{Type: "favlist", ExtID: "123456", Watch: true, SyncMode: syncMode, Extra: "{}", CreatedAt: 1}
			if _, err := a.St.UpsertSource(src); err != nil {
				t.Fatal(err)
			}
			if mode == "once-write-failure" {
				if _, err := a.St.DB.Exec(`CREATE TRIGGER fail_watch BEFORE UPDATE OF watch ON sources BEGIN SELECT RAISE(ABORT,'write failure fixture'); END`); err != nil {
					t.Fatal(err)
				}
			}
			body, _ := json.Marshal(map[string]any{"source_id": src.ID})
			err := a.jobSyncSource(t.Context(), &store.Job{PayloadJSON: string(body)}, func(float64, string) {})
			if mode == "once-write-failure" {
				if err == nil {
					t.Fatal("empty-source completion write failure was hidden")
				}
			} else if err != nil {
				t.Fatal(err)
			}
			saved, err := a.St.GetSource(src.ID)
			if err != nil || saved.Watch != (mode != "once") || saved.LastSyncAt == 0 {
				t.Fatal("empty source has wrong completion policy", saved, err)
			}
			var children int
			if err := a.St.DB.QueryRow(`SELECT COUNT(*) FROM jobs`).Scan(&children); err != nil || children != 0 {
				t.Fatal("empty source queued unexpected children", children, err)
			}
		})
	}
}
