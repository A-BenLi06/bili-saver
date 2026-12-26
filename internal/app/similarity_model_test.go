package app

import (
	"bili-saver/internal/store"
	"encoding/json"
	"testing"
)

func TestSimilarityModel(t *testing.T) {
	a := newTestApp(t)
	for id, m := range map[string]string{"BV1Test00001": "a", "BV1Test00002": "b", "BV1Test00003": "a"} {
		if err := a.St.UpsertVideo(&store.Video{Bvid: id, Status: "ok"}); err != nil {
			t.Fatal(err)
		}
		if err := a.St.AddEmbedding("video", id, m, []float32{1, 0}, "plugin:fixture"); err != nil {
			t.Fatal(err)
		}
	}
	srv, c := journeyHTTP(t, a)
	resp, err := c.Get(srv.URL + "/api/v1/videos/BV1Test00001/similar")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got struct{ Items []struct{ Bvid string } }
	if err = json.NewDecoder(resp.Body).Decode(&got); err != nil || len(got.Items) != 1 || got.Items[0].Bvid != "BV1Test00003" {
		t.Fatal(err, got)
	}
}
