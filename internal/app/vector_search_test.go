package app

import (
	"bili-saver/internal/store"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVectorQuery(t *testing.T) {
	a := newTestApp(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Input, Model string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Input != "orchids" || req.Model != "fixture" || r.URL.Path != "/v1/embeddings" {
			t.Error(req, err)
		}
		fmt.Fprint(w, `{"data":[{"embedding":[1,0]}]}`)
	}))
	defer upstream.Close()
	manifest, _ := json.Marshal(map[string]any{"config": map[string]string{"api_base": upstream.URL + "/v1", "model": "old"}})
	if err := a.St.UpsertPlugin(&store.PluginRow{ID: "ai-search", ManifestJSON: string(manifest), ConfigJSON: `{"model":"fixture"}`, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	for id, model := range map[string]string{"BV1Test00001": "fixture", "BV1Test00002": "other"} {
		if err := a.St.UpsertVideo(&store.Video{Bvid: id, Status: "ok"}); err != nil {
			t.Fatal(err)
		}
		if err := a.St.AddEmbedding("video", id, model, []float32{1, 0}, "plugin:ai-search"); err != nil {
			t.Fatal(err)
		}
	}
	srv, c := journeyHTTP(t, a)
	resp, err := c.Get(srv.URL + "/api/v1/search/vector?q=orchids")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Model string
		Items []struct {
			Bvid  string
			Score float64
		}
	}
	if err = json.NewDecoder(resp.Body).Decode(&out); err != nil || out.Model != "fixture" || len(out.Items) != 1 || out.Items[0].Bvid != "BV1Test00001" || out.Items[0].Score != 1 {
		t.Fatal(out, err)
	}
}
