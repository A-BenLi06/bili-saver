package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"bili-saver/internal/store"
)

// A local once-mode completion shortcut cannot establish upstream completeness.
func TestContradictoryEmptySourceRetainsMonitoring(t *testing.T) {
	a := newTestApp(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/x/v3/fav/resource/list" {
			t.Error("unexpected endpoint", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"code":0,"data":{"info":{"title":"contradictory fixture"},"has_more":true,"medias":[]}}`))
	}))
	defer upstream.Close()
	a.API.SetBase(upstream.URL, upstream.URL)
	src := &store.Source{Type: "favlist", ExtID: "123456", Watch: true, SyncMode: "once", Extra: "{}", CreatedAt: 1}
	if _, err := a.St.UpsertSource(src); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"source_id": src.ID})
	// Resolver still cannot represent incomplete empty enumeration. Until that
	// contract is repaired, retain monitoring rather than adding a permanent
	// early-stop path. This does not assert last_sync_at is authoritative.
	_ = a.jobSyncSource(t.Context(), &store.Job{PayloadJSON: string(body)}, func(float64, string) {})
	saved, err := a.St.GetSource(src.ID)
	if err != nil || !saved.Watch {
		t.Fatal("contradictory upstream page disabled monitoring", saved, err)
	}
}
