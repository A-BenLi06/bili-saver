package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"bili-saver/internal/config"
	"bili-saver/internal/store"
)

func TestStorageCleanup(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.DataDir = dir
	cfg.Admin.Token = "cleanup-test"
	st, err := store.Open(filepath.Join(dir, "bili-saver.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	addOwner := func(id int) {
		if _, err := st.DB.Exec("INSERT INTO videos(bvid,owner_mid,first_archived_at) VALUES(?,?,1)", fmt.Sprint("BV", id), id); err != nil {
			t.Fatal(err)
		}
	}
	addOwner(1)
	s := New(Deps{Cfg: cfg, St: st})
	call, wait, put := cleanupFixture(t, s, cfg, dir)
	keep := []string{"media/faces/1.jpg", "media/faces/3.jpg", "media/faces/4.jpg", "media/faces/note.jpg", "media/faces/6.png", "media/user-avatars/7.jpg", "derived/.cache/manual.jpg", "derived/BV/card.png", "raw/a.json", "media/BV/clip.mp4", "media/BV/video.m4s.part", "logs/service-20010101.log", "logs/custom.log.gz"}
	gone := []string{"media/faces/2.jpg", "derived/.cache/avatar-9.jpg", "derived/.cache/cmt-10.jpg", "logs/service-20010101-123456.log.gz"}
	for _, path := range append(keep, gone...) {
		put(path, "abc", true)
	}
	put("media/faces/5.jpg", "new", false)
	for _, method := range []string{"GET", "POST"} {
		r := httptest.NewRequest(method, "/api/v1/system/storage/cleanup", nil)
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, authUser{Role: "user"}))
		w := httptest.NewRecorder()
		s.handleCleanup(w, r)
		if w.Code != 403 {
			t.Fatal(w.Code)
		}
	}
	call(`{"action":"preview","groups":["unsupported"]}`, 400)
	call(`{"action":"preview","groups":["faces"],"path":"x"}`, 400)
	call(`{"action":"delete"}`, 409)
	const preview = `{"action":"preview","groups":["faces","cache","logs"],"days":30}`
	call(preview, 200)
	j := wait("ready")
	if j.Matched.Files != 6 || j.Matched.Bytes != 18 || j.Groups["faces"].Files != 3 {
		t.Fatal(j)
	}
	put("media/faces/3.jpg", "modified", true)
	put("media/faces/8.jpg", "late", true)
	addOwner(4)
	call(`{"action":"delete","id":"stale"}`, 409)
	del := fmt.Sprintf(`{"action":"delete","id":%q}`, j.ID)
	call(del, 200)
	j = wait("done")
	if j.Removed.Files != 4 || j.Removed.Bytes != 12 || j.Skipped != 2 || j.Failed != 0 {
		t.Fatal(j)
	}
	call(del, 409)
	for _, path := range append(keep, "media/faces/5.jpg", "media/faces/8.jpg") {
		if _, err := os.Stat(filepath.Join(dir, path)); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range gone {
		if _, err := os.Stat(filepath.Join(dir, path)); !os.IsNotExist(err) {
			t.Fatal(path, err)
		}
	}
	call(`{"action":"preview","groups":["uploaders"]}`, 200)
	j = wait("ready")
	if j.Matched.Files != 2 {
		t.Fatal(j)
	}
	call(fmt.Sprintf(`{"action":"cancel","id":%q}`, j.ID), 200)
	wait("idle")
	call(fmt.Sprintf(`{"action":"delete","id":%q}`, j.ID), 409)
	call(preview, 200)
	j = wait("ready")
	s.cleanup.mu.Lock()
	s.cleanup.job.status.Expires = 1
	s.cleanup.mu.Unlock()
	call(fmt.Sprintf(`{"action":"delete","id":%q}`, j.ID), 409)
}

func TestCleanupStoppedBeforeDeletion(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.DataDir = dir
	s := New(Deps{Cfg: cfg})
	if err := os.Mkdir(filepath.Join(dir, "logs"), 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "logs", "service-20200101.log.gz")
	if err := os.WriteFile(path, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	j := &cleanupJob{dataDir: dir, cancel: cancel, plan: map[string][]cleanupEntry{}, dirs: map[string]os.FileInfo{},
		status: cleanupStatus{Groups: map[string]*cleanupTotal{"logs": {}}}}
	if err := s.processCleanup(ctx, j, false); err != nil || j.status.Matched.Files != 1 {
		t.Fatal(err, j.status)
	}
	cancel()
	s.runCleanup(ctx, j, true)
	if _, err := os.Stat(path); err != nil || j.status.State != "stopped" || j.status.Removed.Files != 0 {
		t.Fatal(err, j.status)
	}
}

func TestCleanupRejectsLinkedDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "logs")); err != nil {
		t.Skip(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if child, _, err := openCleanupDir(root, "logs"); err == nil {
		child.Close()
		t.Fatal("followed linked directory")
	}
}

func cleanupFixture(t *testing.T, s *Server, cfg *config.Config, dir string) (func(string, int) cleanupStatus, func(string) cleanupStatus, func(string, string, bool)) {
	h := s.Handler()
	call := func(body string, code int) cleanupStatus {
		method := http.MethodPost
		if body == "" {
			method = http.MethodGet
		}
		r := httptest.NewRequest(method, "/api/v1/system/storage/cleanup", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+cfg.Admin.Token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("got %d %s", w.Code, w.Body)
		}
		var result cleanupStatus
		if code == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	wait := func(state string) cleanupStatus {
		deadline := time.Now().Add(10 * time.Second)
		for {
			r := call("", 200)
			if r.State == state {
				return r
			}
			if (r.State != "scanning" && r.State != "deleting") || time.Now().After(deadline) {
				t.Fatalf("want %s, got %+v", state, r)
			}
			time.Sleep(time.Millisecond)
		}
	}
	put := func(name, value string, old bool) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
		if old {
			ts := time.Now().Add(-40 * 24 * time.Hour)
			if err := os.Chtimes(path, ts, ts); err != nil {
				t.Fatal(err)
			}
		}
	}

	return call, wait, put
}
func TestExplicitArchiveCleanup(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.DataDir = dir
	cfg.Admin.Token = "test-cleanup"
	st, err := store.Open(filepath.Join(dir, "bili-saver.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	gate := new(sync.RWMutex)
	s := New(Deps{Cfg: cfg, St: st, ArchiveWrites: gate})
	defer s.StopCleanup()
	call, wait, put := cleanupFixture(t, s, cfg, dir)
	run := func(q string, args ...any) {
		if _, e := st.DB.Exec(q, args...); e != nil {
			t.Fatal(e)
		}
	}
	hash := strings.Repeat("a", 64)
	video := "media/objects/aa/aa/" + hash + ".mp4"
	raw := "raw/objects/aa/aa/" + hash + ".json.gz"
	tmp := "tmp/downloads/BV1/42/" + hash + "/v80-c7-a1/video.m4s.part"
	gone := []string{video, raw, tmp, tmp + ".segs", tmp + ".resume.json", "media/BV1/danmaku_raw/42-seg-1.proto", "derived/BV1/danmaku/42/full.xml", "media/BV1/p1/BV1-p1.mp4"}
	for _, name := range gone {
		put(name, "abc", true)
	}
	for _, name := range []string{"media/BV1/cover.jpg", "media/BV1/p2/video.m4s.part", "derived/BV1/card.png", "raw/custom.json.gz"} {
		put(name, "keep", true)
	}
	put("media/BV1/p2/video.m4s.part.segs", "keep", false)
	run("INSERT INTO videos(bvid,first_archived_at,downloaded,local_path,last_comments_at,last_danmaku_at) VALUES('BV1',1,1,?,1,1)", video)
	run("INSERT INTO comments(rpid,bvid,first_seen_at,last_seen_at) VALUES(1,'BV1',1,1),(2,'BV2',1,unixepoch()),(3,'BV2',1,1)")
	run("INSERT INTO comments_fts(rowid,rpid,content) VALUES(1,1,'test')")
	run("INSERT INTO comment_sync_state(bvid) VALUES('BV1')")
	run("INSERT INTO danmaku(dmid,bvid,cid,first_seen_at,last_seen_at) VALUES(4,'BV1',42,1,1)")
	run("INSERT INTO danmaku_sync_state(bvid,cid) VALUES('BV1',42)")
	run("INSERT INTO archive_assets(bvid,cid,role,origin,sha256,size,storage_key,provenance,created_at,verified_at) VALUES('BV1',42,'video','bilibili',?,3,?,'test',1,1)", hash, video)
	run("INSERT INTO snapshots(endpoint,params_json,resp_hash,body_path,fetched_at) VALUES('test','',?,?,1)", hash, raw)
	run("INSERT INTO collection_runs(bvid,epoch,options,state,started_at) VALUES('BV1',1,'{}','complete',1)")
	run("INSERT INTO collection_components(run_id,cid,component,epoch,state,started_at) VALUES(1,42,'danmaku',1,'complete',1)")
	run("INSERT INTO collection_run_snapshots VALUES(1,42,'danmaku',1)")
	const preview = `{"action":"preview","groups":["video","raw","comments","danmaku","checkpoints"],"days":30}`
	confirm := func(id string) string { return fmt.Sprintf(`{"action":"delete","id":%q,"confirm_archive":true}`, id) }
	call(preview, 200)
	j := wait("ready")
	if j.Matched.Files != len(gone) || j.Matched.Rows != 4 {
		t.Fatalf("%+v", j)
	}
	call(fmt.Sprintf(`{"action":"delete","id":%q}`, j.ID), 400)
	gate.RLock()
	call(confirm(j.ID), 409)
	gate.RUnlock()
	run("INSERT INTO snapshots(endpoint,params_json,resp_hash,body_path,fetched_at) VALUES('new','',?,?,unixepoch())", hash, raw)
	call(confirm(j.ID), 200)
	wait("error")
	call(preview, 200)
	j = wait("ready")
	if j.Groups["raw"].Files != 0 {
		t.Fatal("new snapshot shares body")
	}
	run("DELETE FROM snapshots WHERE endpoint='new'")
	call(preview, 200)
	j = wait("ready")
	run("CREATE TRIGGER reject_cleanup BEFORE DELETE ON snapshots BEGIN SELECT RAISE(ABORT,'rollback'); END")
	call(confirm(j.ID), 200)
	wait("error")
	run("DROP TRIGGER reject_cleanup")
	call(preview, 200)
	j = wait("ready")
	if j.Matched.Files != len(gone) || j.Matched.Rows != 4 {
		t.Fatal("rollback failed", j)
	}
	call(confirm(j.ID), 200)
	j = wait("done")
	if j.Removed.Files != len(gone) || j.Removed.Rows != 4 {
		t.Fatal(j)
	}
	for _, name := range gone {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatal(name, err)
		}
	}
	for _, name := range []string{"media/BV1/cover.jpg", "media/BV1/p2/video.m4s.part", "media/BV1/p2/video.m4s.part.segs", "derived/BV1/card.png", "raw/custom.json.gz"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, query := range []string{"comments WHERE bvid='BV1'", "comments_fts", "danmaku", "comment_sync_state", "danmaku_sync_state", "archive_assets", "snapshots", "collection_run_snapshots", "videos WHERE downloaded<>0 OR local_path<>'' OR last_comments_at<>0 OR last_danmaku_at<>0"} {
		var n int
		if err := st.DB.QueryRow("SELECT count(*) FROM " + query).Scan(&n); err != nil || n != 0 {
			t.Fatal(query, n, err)
		}
	}
	call(`{"action":"preview","groups":["comments"]}`, 200)
	j = wait("ready")
	if j.Matched.Rows != 2 || j.Matched.Files != 0 {
		t.Fatal("record-only cleanup", j)
	}
	call(confirm(j.ID), 200)
	if j = wait("done"); j.Removed.Rows != 2 {
		t.Fatal(j)
	}
}
