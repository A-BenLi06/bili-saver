package server

import (
	"bili-saver/internal/config"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mediaSecurityFixture(t *testing.T) (*Server, string) {
	t.Helper()
	cfg := config.Defaults()
	cfg.DataDir = t.TempDir()
	cfg.Teriteri.Enabled = false
	cfg.Normalize()
	root := filepath.Join(cfg.DataDir, "media")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	s := &Server{Deps: Deps{Cfg: cfg}, mux: http.NewServeMux()}
	s.registerMedia()
	return s, root
}

func mediaRequest(s *Server, method, path, byteRange string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	if byteRange != "" {
		r.Header.Set("Range", byteRange)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func TestPublicMediaPreservesGuestRangeAndHead(t *testing.T) {
	s, root := mediaSecurityFixture(t)
	if err := os.WriteFile(filepath.Join(root, "video.mp4"), []byte("0123456789"), 0600); err != nil {
		t.Fatal(err)
	}
	w := mediaRequest(s, "GET", "/media/media/video.mp4", "bytes=2-5")
	if w.Code != 206 || w.Body.String() != "2345" || w.Header().Get("Content-Range") != "bytes 2-5/10" {
		t.Fatal("guest range broken", w.Code, w.Header(), w.Body.String())
	}
	w = mediaRequest(s, "HEAD", "/media/media/video.mp4", "")
	if w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("Content-Length") != "10" {
		t.Fatal("guest HEAD broken", w.Code, w.Header(), w.Body.String())
	}
}

func TestPublicMediaSupportsRelativeArchiveRootAndLiteralDots(t *testing.T) {
	s, root := mediaSecurityFixture(t)
	if err := os.WriteFile(filepath.Join(root, "clip..mp4"), []byte("media-bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(cwd, s.Deps.Cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	s.Deps.Cfg.DataDir = relative
	w := mediaRequest(s, "GET", "/media/media/clip..mp4", "")
	if w.Code != 200 || w.Body.String() != "media-bytes" {
		t.Fatal("relative archive path or literal filename rejected", w.Code, w.Body.String())
	}
}

func TestMediaRejectsConfiguredPrivateFilesInsidePublicDirectory(t *testing.T) {
	s, root := mediaSecurityFixture(t)
	s.Deps.Cfg.Bilibili.CookieFile = filepath.Join(root, "session.json")
	s.Deps.ConfigPath = filepath.Join(root, "node.yaml")
	s.Deps.Cfg.Log.File = filepath.Join(root, "service.log")
	s.Deps.Cfg.Plugins.Dir = filepath.Join(root, "plugin-code")
	for _, key := range []string{"session.json", "node.yaml", "node.yaml.bak", "service.log", "plugin-code/provider/manifest.yaml", ".private-test", ".PRIVATE-test"} {
		t.Run(key, func(t *testing.T) {
			path := filepath.Join(root, filepath.FromSlash(key))
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("private-marker"), 0600); err != nil {
				t.Fatal(err)
			}
			w := mediaRequest(s, "GET", "/media/media/"+key, "")
			if w.Code < 400 || strings.Contains(w.Body.String(), "private-marker") {
				t.Fatal("configured private file was public", w.Code, w.Body.String())
			}
		})
	}
}

func TestMediaRejectsHardlinkAliasesOfPrivateFiles(t *testing.T) {
	for _, name := range []string{"cookies.json", "credentials.json", "bili-saver.db", "bili-saver.db-wal"} {
		t.Run(name, func(t *testing.T) {
			s, root := mediaSecurityFixture(t)
			privatePath := filepath.Join(s.Deps.Cfg.DataDir, name)
			if err := os.WriteFile(privatePath, []byte("private-marker"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Link(privatePath, filepath.Join(root, "alias.mp4")); err != nil {
				t.Fatal("cannot create same-volume hardlink fixture", err)
			}
			w := mediaRequest(s, "GET", "/media/media/alias.mp4", "")
			if w.Code < 400 || strings.Contains(w.Body.String(), "private-marker") {
				t.Fatal("private file hardlink was public", w.Code, w.Body.String())
			}
		})
	}
}

func TestMediaRejectsTraversalDirectoryAndSymlinkEscape(t *testing.T) {
	s, root := mediaSecurityFixture(t)
	privatePath := filepath.Join(s.Deps.Cfg.DataDir, "cookies.json")
	if err := os.WriteFile(privatePath, []byte("private-marker"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "directory"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/media/cookies.json", "/media/media/%2e%2e/cookies.json", "/media/media/..%5ccookies.json", "/media/media/directory/"} {
		w := mediaRequest(s, "GET", path, "")
		if w.Code >= 200 && w.Code < 300 || strings.Contains(w.Body.String(), "private-marker") {
			t.Fatal("private path or directory became public", path, w.Code, w.Body.String())
		}
	}
	if err := os.Symlink(privatePath, filepath.Join(root, "escape.mp4")); err != nil {
		t.Skip("symlink creation is unavailable: ", err)
	}
	w := mediaRequest(s, "GET", "/media/media/escape.mp4", "")
	if w.Code < 400 || strings.Contains(w.Body.String(), "private-marker") {
		t.Fatal("symlink escape was public", w.Code, w.Body.String())
	}
}
