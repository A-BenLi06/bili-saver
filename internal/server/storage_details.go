package server

import (
	"net/http"
	"sync/atomic"

	"bili-saver/internal/sysres"
)

func (s *Server) handleStorageDetails(w http.ResponseWriter, r *http.Request) {
	cfg := s.Deps.Cfg.View()
	archive := sysres.ReadArchiveStorageCached(cfg.DataDir)
	var details *sysres.ArchiveDetails
	if archive.Sizes != nil {
		details = archive.Sizes.Details
	}
	writeJSON(w, http.StatusOK, map[string]any{"archive": archive, "details": details, "avatar_scope": cfg.Collector.AvatarScope})
}

var exportingInventory atomic.Bool

func (s *Server) handleStorageFiles(w http.ResponseWriter, r *http.Request) {
	if !exportingInventory.CompareAndSwap(false, true) {
		http.Error(w, "文件清单正在导出，请稍后重试", http.StatusTooManyRequests)
		return
	}
	defer exportingInventory.Store(false)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="archive-files.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	if err := sysres.ExportArchiveFiles(r.Context(), s.Deps.Cfg.View().DataDir, w); err != nil {
		panic(http.ErrAbortHandler)
	}
}
