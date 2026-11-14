package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func configureJourneyUpstream(t *testing.T, a *App) (string, string) {
	t.Helper()
	if err := os.WriteFile(a.Cfg.View().CookiePath(), []byte(`[{"name":"SESSDATA","value":"journey-fixture","domain":".bilibili.com","path":"/"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.API.LoadCookies(a.Cfg.View().CookiePath()); err != nil {
		t.Fatal(err)
	}
	bvid := "BV1xx411c7mD"
	comment := strings.Repeat("long fixture comment 世界 ", 100)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var data any
		switch r.URL.Path {
		case "/x/web-interface/view":
			data = map[string]any{"bvid": bvid, "aid": 111, "title": "Journey collection", "videos": 2, "duration": 20,
				"owner": map[string]any{"mid": 0, "name": "fixture"}, "stat": map[string]any{"reply": 1},
				"pages": []map[string]any{{"cid": 101, "page": 1, "part": "first", "duration": 10}, {"cid": 102, "page": 2, "part": "second", "duration": 10}}}
		case "/x/web-interface/nav":
			data = map[string]any{"isLogin": true, "wbi_img": map[string]string{
				"img_url": "https://fixture.invalid/7cd084941338484aae1ad9425b94feee.png",
				"sub_url": "https://fixture.invalid/4932ca060261963d2e9c20273d95603c.png"}}
		case "/x/frontend/finger/spi":
			data = map[string]string{"b_3": "fixture-buvid3", "b_4": "fixture-buvid4"}
		case "/x/tag/archive/tags":
			data = []any{}
		case "/x/web-interface/view/conclusion/get":
			data = map[string]any{}
		case "/x/player/wbi/v2":
			data = map[string]any{"subtitle": map[string]any{"subtitles": []any{}}}
		case "/x/v2/dm/web/seg.so", "/x/v2/dm/wbi/web/seg.so":
			w.Header().Set("Content-Type", "application/octet-stream")
			return // Valid empty protobuf segment; source reports zero danmaku.
		case "/x/v2/reply/wbi/main":
			data = map[string]any{"cursor": map[string]any{"is_end": true, "next": 0, "all_count": 1}, "replies": []map[string]any{
				{"rpid": 123, "ctime": 1, "member": map[string]any{"mid": 0, "uname": "fixture"}, "content": map[string]string{"message": comment}}}}
		default:
			t.Errorf("unexpected upstream path: %s", r.URL.Path)
			http.Error(w, "unexpected fixture endpoint", http.StatusNotFound)
			return
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": data}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(upstream.Close)
	a.API.SetBase(upstream.URL, upstream.URL)
	return bvid, comment
}

func TestAddCollectionJourney(t *testing.T) {
	a := newTestApp(t)
	bvid, comment := configureJourneyUpstream(t, a)
	srv, client := journeyHTTP(t, a)
	resp, err := client.Post(srv.URL+"/api/v1/add", "application/json", strings.NewReader(`{"input":"`+bvid+`","download":false,"sync_mode":"once","confirm_hot":true}`))
	if err != nil {
		t.Fatal(err)
	}
	var added struct {
		Queued bool `json:"queued"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&added); err != nil || resp.StatusCode != 200 || !added.Queued {
		t.Fatal("source was not queued", resp.StatusCode, err)
	}
	resp.Body.Close()
	var queued int
	if err := a.St.DB.QueryRow(`SELECT COUNT(*) FROM jobs WHERE state='queued'`).Scan(&queued); err != nil || queued != 1 {
		t.Fatal("add did not durably queue work", queued, err)
	}
	if err := a.Mgr.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		var done, failed, active int
		if err := a.St.DB.QueryRow(`SELECT COALESCE(SUM(state='done'),0),COALESCE(SUM(state='failed'),0),COALESCE(SUM(state IN ('queued','running')),0) FROM jobs`).Scan(&done, &failed, &active); err != nil {
			t.Fatal(err)
		}
		if failed != 0 {
			jobs, _ := a.St.ListJobs(10, []string{"failed"})
			body, _ := json.Marshal(jobs)
			t.Fatal("collection failed", string(body))
		}
		if done == 2 && active == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("collection did not finish", done, active)
		}
		time.Sleep(10 * time.Millisecond)
	}
	comments, err := a.St.ListComments(bvid, "", 10, 0)
	if err != nil || len(comments) != 1 || comments[0].Content != comment {
		t.Fatal("collected comment mismatch", comments, err)
	}
	var pages int
	if err := a.St.DB.QueryRow(`SELECT COUNT(*) FROM current_pages WHERE bvid=? AND cid IN (101,102)`, bvid).Scan(&pages); err != nil || pages != 2 {
		t.Fatal("collected parts mismatch", pages, err)
	}
	runs, err := a.St.CollectionRuns(bvid, 1)
	if err != nil || len(runs) != 1 || runs[0].State != "complete" {
		t.Fatal("collection audit not complete", runs, err)
	}
	var raw int
	if err := a.St.DB.QueryRow(`SELECT COUNT(*) FROM collection_run_snapshots WHERE run_id=?`, runs[0].ID).Scan(&raw); err != nil || raw < 4 {
		t.Fatal("raw evidence not linked", raw, err)
	}
	resp, err = client.Get(srv.URL + "/api/v1/videos/" + bvid)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != 200 || !strings.Contains(string(body), "Journey collection") {
		t.Fatal("collected result unavailable through detail", resp.StatusCode, err)
	}
}
