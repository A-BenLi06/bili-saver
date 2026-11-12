package server

import (
	"bili-saver/internal/archivepath"
	"bili-saver/internal/config"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Guest playback is public by design; the media subtree is the publication
// boundary. Configuration cannot opt private node files into that boundary.
func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request) {
	rel := strings.ReplaceAll(strings.TrimPrefix(r.URL.Path, "/media/"), "\\", "/")
	for _, part := range strings.Split(rel, "/") {
		if part == ".." || strings.ContainsAny(part, ":\x00") || strings.HasPrefix(strings.ToLower(part), ".private-") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
	}
	rel = path.Clean(rel)
	if !strings.HasPrefix(rel, "media/") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	cfg := s.Deps.Cfg.View()
	root, err := filepath.Abs(filepath.Join(cfg.DataDir, "media"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(rel, "media/")))
	physicalRoot, err := filepath.EvalSymlinks(root)
	physical, fileErr := filepath.EvalSymlinks(full)
	if err != nil || fileErr != nil || !archivepath.Within(physicalRoot, physical) {
		http.NotFound(w, r)
		return
	}
	expected, err := os.Stat(physical)
	if err != nil || !expected.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(physical)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(expected, info) {
		http.NotFound(w, r)
		return
	}
	private, err := s.privateMediaFile(cfg, physical, info)
	if err != nil {
		http.Error(w, "media publication check unavailable", http.StatusServiceUnavailable)
		return
	}
	if private {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Keep the verified handle: ServeFile would reopen a mutable pathname.
	http.ServeContent(&countingWriter{ResponseWriter: w}, r, filepath.Base(rel), info.ModTime(), f)
}

func (s *Server) privateMediaFile(cfg *config.Config, physical string, info os.FileInfo) (bool, error) {
	if cfg.Plugins.Dir != "" {
		dir, err := archivepath.Canonical(cfg.Plugins.Dir)
		if err != nil {
			return false, err
		}
		if archivepath.Within(dir, physical) {
			return true, nil
		}
	}
	files := []string{cfg.CookiePath(), cfg.Log.File, s.Deps.ConfigPath}
	if s.Deps.ConfigPath != "" {
		files = append(files, s.Deps.ConfigPath+".bak")
	}
	for _, name := range []string{"bili-saver.db", "bili-saver.db-wal", "bili-saver.db-shm", "bili-saver.db-journal", "cookies.json", "credentials.json", "bootstrap-credentials.json", "startup-config.yaml"} {
		files = append(files, filepath.Join(cfg.DataDir, name))
	}
	for _, file := range files {
		if file == "" {
			continue
		}
		private, err := os.Stat(file)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return false, err
		}
		if os.SameFile(private, info) {
			return true, nil
		}
	}
	return false, nil
}
