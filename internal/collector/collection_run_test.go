package collector

import (
	"bili-saver/internal/biliapi"
	"bili-saver/internal/config"
	"bili-saver/internal/store"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func runCollector(t *testing.T) (*Collector, *mockBili) {
	t.Helper()
	mock := newMockBili(t)
	cfg := config.Defaults()
	cfg.DataDir = t.TempDir()
	cfg.Collector.CommentFullHours = 0
	cfg.Download.DownloadDanmaku = false
	st, err := store.Open(filepath.Join(cfg.DataDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	api, err := biliapi.New(writeLoginCookie(t), 1, "test")
	if err != nil {
		t.Fatal(err)
	}
	api.SetBase(mock.srv.URL, mock.srv.URL)
	return New(st, api, cfg, nil, nil), mock
}
func TestDegradedRunRetainsRawEvidenceWithoutAdvancingFreshness(t *testing.T) {
	c, mock := runCollector(t)
	if _, err := c.ArchiveVideo(t.Context(), "BV1Test00001"); err != nil {
		t.Fatal(err)
	}
	before, _ := c.St.GetVideo("BV1Test00001")
	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "seg.so"):
			w.Write([]byte("malformed protobuf"))
		case strings.HasSuffix(r.URL.Path, "list.so"):
			w.Write([]byte(`<i><d p="1,1,25,1,1,0,1,999">retained fallback</d></i>`))
		default:
			mock.srv.Config.Handler.ServeHTTP(w, r)
		}
	}))
	defer fallback.Close()
	c.API.SetBase(fallback.URL, fallback.URL)
	result, err := c.ArchiveVideo(t.Context(), "BV1Test00001")
	if err != nil {
		t.Fatal(err)
	}
	after, _ := c.St.GetVideo("BV1Test00001")
	if after.LastDanmakuAt != before.LastDanmakuAt || result.Complete || len(result.Warnings) == 0 {
		t.Fatal("fallback counted as complete refresh")
	}
	runs, err := c.St.CollectionRuns("BV1Test00001", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].State != "partial" || runs[1].State != "complete" {
		t.Fatalf("missing immutable history: %+v", runs)
	}
	for _, step := range runs[0].Components {
		if step.Component == "danmaku" {
			if step.State != "partial" || step.Eligible || step.Acknowledged || step.Snapshots < 2 {
				t.Fatalf("invalid fallback evidence: %+v", step)
			}
			return
		}
	}
	t.Fatal("missing danmaku audit")
}
func TestMetadataStatsFailureDoesNotPublishFreshObservation(t *testing.T) {
	c, _ := runCollector(t)
	if _, err := c.ArchiveVideo(t.Context(), "BV1Test00001"); err != nil {
		t.Fatal(err)
	}
	before, _ := c.St.GetVideo("BV1Test00001")
	if _, err := c.St.DB.Exec(`CREATE TRIGGER fail_stats BEFORE INSERT ON video_stats_history BEGIN SELECT RAISE(FAIL,'disk full fixture'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ArchiveVideo(t.Context(), "BV1Test00001"); err == nil {
		t.Fatal("stats persistence failure hidden")
	}
	after, _ := c.St.GetVideo("BV1Test00001")
	if before.LastStatsAt != after.LastStatsAt || before.LastSyncAt != after.LastSyncAt {
		t.Fatal("failed stats commit advanced freshness")
	}
	runs, err := c.St.CollectionRuns("BV1Test00001", 1)
	if err != nil || runs[0].State != "failed" || runs[0].Components[0].Snapshots == 0 {
		t.Fatal("failed attempt/raw evidence missing", runs, err)
	}
}
