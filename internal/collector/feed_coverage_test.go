package collector

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"

	"testing"

	"bili-saver/internal/biliapi"
	"bili-saver/internal/config"
	"bili-saver/internal/store"
)

const feedTestID = "BV1Test00001"

// Keep the original local fixture for unrelated endpoints. No production API.
func feedCollector(t *testing.T, override func(http.ResponseWriter, *http.Request) bool) *Collector {
	t.Helper()
	mock := newMockBili(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/x/frontend/finger/spi" {
			fmt.Fprint(w, `{"code":0,"data":{"b_3":"fixture","b_4":"fixture"}}`)
			return
		}
		if !override(w, r) {
			mock.srv.Config.Handler.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	cfg := config.Defaults()
	cfg.DataDir = t.TempDir()
	cfg.Collector.CommentFullHours = 0
	cfg.Normalize()
	st, err := store.Open(filepath.Join(cfg.DataDir, "archive.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	api, err := biliapi.New(writeLoginCookie(t), 1, "review")
	if err != nil {
		t.Fatal(err)
	}
	api.SetBase(upstream.URL, upstream.URL)
	return New(st, api, cfg, nil, nil)
}

func TestUnfinishedDynamicFeed(t *testing.T) {
	for _, tail := range []string{`{"has_more":true,"items":[]}`, `{"has_more":true,"offset":"next","items":[{"id_str":"1","type":"DYNAMIC_TYPE_WORD"}]}`} {
		calls := 0
		c := feedCollector(t, func(w http.ResponseWriter, r *http.Request) bool {
			calls++
			body := tail
			if calls == 1 {
				body = `{"has_more":true,"offset":"next","items":[{"id_str":"1","type":"DYNAMIC_TYPE_WORD"}]}`
			}
			w.Write([]byte(`{"code":0,"data":` + body + "}"))
			return true
		})
		if err := c.St.UpsertSpacePost(&store.SpacePost{Mid: 42, PostID: "2", Kind: "dynamic", Origin: "bilibili", Raw: "{}"}); err != nil {
			t.Fatal(err)
		}
		_, err := c.SyncSpaceDynamics(t.Context(), 42)
		n, gone, e := c.St.CountSpacePosts(42, "")
		if err != nil || e != nil || gone != 0 || n != 2 || calls != 2 {
			t.Fatal(err, e, n, gone, calls)
		}
	}
}
