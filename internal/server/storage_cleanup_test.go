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
	call(`{"action":"preview","groups":["raw"]}`, 400)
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
