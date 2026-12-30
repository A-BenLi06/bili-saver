package server

// 管理 REST API（/api/v1/*）。

import (
	"archive/zip"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"reflect"

	"bili-saver/internal/metrics"

	"bili-saver/internal/archiveops"
	"bili-saver/internal/biliapi"
	"bili-saver/internal/collector"
	"bili-saver/internal/config"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"bili-saver/internal/bilicats"
	"bili-saver/internal/logging"
	"bili-saver/internal/media"
	"bili-saver/internal/resolver"
	"bili-saver/internal/store"
	"bili-saver/internal/sysres"
)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func errJSON(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

// hotReason 热门视频二次确认文案；空串=未达阈值（或提示已禁用）。
// 评论全量翻页的耗时随评论数线性增长，热门视频手动补档前应让用户知情。
func (s *Server) hotReason(view, reply int) string {
	cfg := s.Deps.Cfg.View().Collector
	hot := false
	parts := []string{}
	if cfg.HotVideoViews > 0 && view >= cfg.HotVideoViews {
		hot = true
		parts = append(parts, fmt.Sprintf("播放 %s", hotHumanize(view)))
	}
	if cfg.HotVideoReplies > 0 && reply >= cfg.HotVideoReplies {
		hot = true
		parts = append(parts, fmt.Sprintf("评论 %s", hotHumanize(reply)))
	}
	if !hot {
		return ""
	}
	return fmt.Sprintf("该视频为热门视频（%s）：全量归档评论可能耗时较久，确认继续？", strings.Join(parts, " / "))
}

func hotHumanize(n int) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1f万", float64(n)/10000)
	}
	return strconv.Itoa(n)
}

func (s *Server) registerAdmin() {
	s.mux.HandleFunc("GET /api/v1/guide", s.handleGuide)
	s.mux.HandleFunc("GET /api/v1/archive/export", s.handleCoreExport)
	s.mux.HandleFunc("GET /api/v1/archive/deliveries", s.handleDeliveries)
	s.mux.HandleFunc("GET /api/v1/archive/catalog", func(w http.ResponseWriter, r *http.Request) {
		value, err := archiveops.ExportCatalog(s.Deps.St)
		if err != nil {
			errJSON(w, 500, err)
			return
		}
		writeJSON(w, 200, value)
	})

	m := s.mux
	m.HandleFunc("GET /api/v1/stats", s.handleStats)
	m.HandleFunc("GET /api/v1/live", s.handleLive)
	m.HandleFunc("GET /api/v1/system/res", s.handleSystemRes)
	m.HandleFunc("GET /api/v1/system/storage", s.handleStorageDetails)
	m.HandleFunc("GET /api/v1/system/storage/files.csv", s.handleStorageFiles)
	m.HandleFunc("GET /api/v1/system/storage/cleanup", s.handleCleanup)
	m.Handle("POST /api/v1/system/storage/cleanup", http.NewCrossOriginProtection().Handler(http.HandlerFunc(s.handleCleanup)))
	m.HandleFunc("POST /api/v1/add", s.handleAdd)
	m.HandleFunc("GET /api/v1/resolve", s.handleResolve)
	m.HandleFunc("GET /api/v1/sources", s.handleListSources)
	m.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	m.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	m.HandleFunc("GET /api/v1/auth/me", s.handleMe)
	m.HandleFunc("GET /api/v1/account", s.handleAccount)
	m.HandleFunc("PATCH /api/v1/account", s.handleAccount)
	m.HandleFunc("POST /api/v1/account/avatar", s.handleAccountAvatar)
	m.HandleFunc("DELETE /api/v1/account/avatar", s.handleAccountAvatar)
	m.HandleFunc("POST /api/v1/account/password", s.handleAccountPassword)
	m.HandleFunc("GET /api/v1/users", s.multiUserOnly(s.handleListUsers))
	m.HandleFunc("POST /api/v1/users", s.multiUserOnly(s.handleCreateUser))
	m.HandleFunc("PATCH /api/v1/users/{id}", s.multiUserOnly(s.handlePatchUser))
	m.HandleFunc("DELETE /api/v1/users/{id}", s.multiUserOnly(s.handleDeleteUser))
	m.HandleFunc("GET /api/v1/tiers", s.multiUserOnly(s.handleListTiers))
	m.HandleFunc("POST /api/v1/tiers", s.multiUserOnly(s.handleUpsertTier))
	m.HandleFunc("PATCH /api/v1/tiers/{id}", s.multiUserOnly(s.handleUpsertTier))
	m.HandleFunc("DELETE /api/v1/tiers/{id}", s.multiUserOnly(s.handleDeleteTier))
	m.HandleFunc("GET /api/v1/logs", s.handleLogs)
	m.HandleFunc("GET /api/v1/logs/export", s.handleLogsExport)
	m.HandleFunc("GET /api/v1/sources/{id}/posts", s.handleSourcePosts)
	m.HandleFunc("DELETE /api/v1/sources/{id}", s.handleDeleteSource)
	m.HandleFunc("POST /api/v1/sources/{id}/sync", s.handleSyncSource)
	m.HandleFunc("PATCH /api/v1/sources/{id}", s.handlePatchSource)
	m.HandleFunc("GET /api/v1/videos", s.handleListVideos)
	m.HandleFunc("GET /api/v1/videos/{bvid}", s.handleVideoDetail)
	m.HandleFunc("POST /api/v1/videos/{bvid}/local-open", s.handleLocalOpen)
	m.HandleFunc("GET /api/v1/videos/{bvid}/play/{server}", s.handleMediaPlay)
	m.HandleFunc("POST /api/v1/libraries/{id}/local-open", s.handleLibraryLocalOpen)
	m.HandleFunc("GET /api/v1/videos/{bvid}/comments", s.handleVideoComments)
	m.HandleFunc("GET /api/v1/videos/{bvid}/danmaku", s.handleVideoDanmaku)
	m.HandleFunc("POST /api/v1/jobs/{id}/retry", s.handleJobRetry)
	m.HandleFunc("GET /api/v1/videos/{bvid}/card", s.handleVideoCard)
	m.HandleFunc("POST /api/v1/videos/{bvid}/archive", s.handleArchiveVideo)
	m.HandleFunc("POST /api/v1/videos/{bvid}/download", s.handleDownloadVideo)
	m.HandleFunc("GET /api/v1/comments/search", s.handleCommentSearch)
	m.HandleFunc("GET /api/v1/jobs", s.handleJobs)
	m.HandleFunc("POST /api/v1/sync-now", s.handleSyncNow)
	m.HandleFunc("GET /api/v1/config", s.handleConfig)
	m.HandleFunc("PATCH /api/v1/config", s.handlePatchConfig)
	m.HandleFunc("GET /api/v1/login/status", s.handleLoginStatus)
	m.HandleFunc("POST /api/v1/login/logout", s.handleLoginLogout)
	m.HandleFunc("GET /api/v1/login/avatar", s.handleLoginAvatar)
	m.HandleFunc("GET /api/v1/login/qr", s.handleLoginQR)
	m.HandleFunc("GET /api/v1/login/qr/poll", s.handleLoginPoll)
	m.HandleFunc("GET /api/v1/plugins", s.handlePlugins)
	m.HandleFunc("POST /api/v1/plugins/reload", s.handlePluginsReload)
	m.HandleFunc("POST /api/v1/plugins/{id}/enabled", s.handlePluginEnabled)
	m.HandleFunc("POST /api/v1/media/rebuild", s.handleMediaRebuild)
	m.HandleFunc("POST /api/v1/images/backfill", s.handleImagesBackfill)
	m.HandleFunc("POST /api/v1/levels/backfill", s.handleLevelsBackfill)
	m.HandleFunc("GET /api/v1/tracks", s.handleTracks)
	m.HandleFunc("GET /api/v1/media-servers/status", s.handleMediaServersStatus)
	m.HandleFunc("GET /api/v1/libraries", s.handleListLibraries)
	m.HandleFunc("GET /api/v1/libraries/route-test", s.handleRouteTest)
	m.HandleFunc("POST /api/v1/libraries", s.handleCreateLibrary)
	m.HandleFunc("PATCH /api/v1/libraries/{id}", s.handlePatchLibrary)
	m.HandleFunc("DELETE /api/v1/libraries/{id}", s.handleDeleteLibrary)
	m.HandleFunc("POST /api/v1/libraries/{id}/rebuild", s.handleLibraryRebuild)
	m.HandleFunc("GET /api/v1/search/vector", s.handleVectorSearch)
	m.HandleFunc("GET /api/v1/videos/{bvid}/similar", s.handleSimilarVideos)
	m.HandleFunc("GET /api/v1/relations/{type}/{id}", s.handleRelations)
	m.HandleFunc("GET /api/v1/teriteri/status", s.handleTeriteriStatus)
	m.HandleFunc("POST /api/v1/teriteri/install", s.handleTeriteriInstall)
}

// ---- TeriTeri 多端（一键安装 / 站点状态） ----

// handleTeriteriStatus 多端站点状态 + 安装任务进度。
func (s *Server) handleTeriteriStatus(w http.ResponseWriter, r *http.Request) {
	if s.Deps.Teri == nil {
		writeJSON(w, 200, map[string]any{"available": false, "reason": "未启用"})
		return
	}
	st := s.Deps.Teri.Status()
	st["available"] = true
	writeJSON(w, 200, st)
}

// handleTeriteriInstall 启动一键安装（克隆+构建用户端与管理员端）。
func (s *Server) handleTeriteriInstall(w http.ResponseWriter, r *http.Request) {
	if s.Deps.Teri == nil {
		errJSON(w, 503, fmt.Errorf("TeriTeri 多端未启用"))
		return
	}
	if err := s.Deps.Teri.Installer().Start(s.Deps.Cfg.View().Teriteri.ClientAddr); err != nil {
		errJSON(w, 409, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ---- 概览 ----

func (s *Server) handleStats(w http.ResponseWriter, _ *http.Request) {
	st, err := s.Deps.St.ArchiveStats()
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	sources, _ := s.Deps.St.ListSources()
	writeJSON(w, 200, map[string]any{
		"archive": st,
		"sources": len(sources),
		"login":   s.Deps.API.CachedLogin(reqCtx()),
		"ffmpeg":  s.ffmpegOK(),
	})
}

func (s *Server) ffmpegOK() bool {
	_, err := exec.LookPath(s.Deps.Cfg.View().FFmpegPath())
	return err == nil
}

// ---- 添加源 / 直接归档 ----

type addReq struct {
	Input            string `json:"input"`
	Watch            *bool  `json:"watch"`
	Download         *bool  `json:"download"`
	IntervalMin      int    `json:"interval_minutes"`  // 完整重同步间隔，0=全局默认
	SyncMode         string `json:"sync_mode"`         // once | interval（默认 interval）
	IntervalComments int    `json:"interval_comments"` // 0=跟随主间隔，-1=从不
	IntervalDanmaku  int    `json:"interval_danmaku"`
	IntervalSubs     int    `json:"interval_subtitles"`
	SpaceScope       string `json:"space_scope"` // UP主源归档范围（空=全部；none=全部关闭）
	ConfirmHot       bool   `json:"confirm_hot"` // 热门视频二次确认后的重提交
}

func (s *Server) handleAdd(w http.ResponseWriter, r *http.Request) {
	var req addReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		errJSON(w, 400, err)
		return
	}
	in, err := resolver.Normalize(r.Context(), req.Input)
	if err != nil {
		errJSON(w, 400, err)
		return
	}
	watch := true
	if req.Watch != nil {
		watch = *req.Watch
	}
	download := s.Deps.Cfg.View().Download.AutoDownload
	if req.Download != nil {
		download = *req.Download
	}
	au := s.currentUser(r)
	userMode := au.Role == "user"
	var tier *store.UserTier
	if userMode {
		if t, err := s.Deps.St.GetTier(au.TierID); err == nil {
			tier = t
		}
		if n, err := s.Deps.St.CountUserAddsToday(au.ID); err == nil && tier != nil && n >= tier.MaxDailyAdds {
			errJSON(w, 403, errStr(fmt.Sprintf("今日添加额度已用完（等级「%s」每日 %d 个），明天再试或联系管理员", tier.Name, tier.MaxDailyAdds)))
			return
		}
	}
	// 热门视频二次确认：手动补档前告知评论全量翻页的耗时代价（自动化路径不打扰；用户端不做）
	if in.Type == resolver.TypeVideo && !req.ConfirmHot && au.Role != "user" {
		if vv, err := s.Deps.API.VideoView(r.Context(), in.ExtID); err == nil {
			if reason := s.hotReason(vv.StatStat.View, vv.StatStat.Reply); reason != "" {
				writeJSON(w, 200, map[string]any{
					"need_confirm": true, "reason": reason,
					"view": vv.StatStat.View, "reply": vv.StatStat.Reply,
				})
				return
			}
		}
	}

	// 视频源：登记（可选监控）并直接归档；其余建立监控源并展开
	syncMode := req.SyncMode
	if syncMode != "once" {
		syncMode = "interval"
	}
	src := &store.Source{
		Type: string(in.Type), ExtID: in.ExtID, Extra: in.ExtraJSON(),
		Title: in.String(), Watch: watch,
		SyncIntervalMinutes: req.IntervalMin, SyncMode: syncMode,
		IntervalCommentsMin: req.IntervalComments,
		IntervalDanmakuMin:  req.IntervalDanmaku,
		IntervalSubsMin:     req.IntervalSubs,
		CreatedAt:           store.Now(),
	}
	src.UserID = au.ID
	if userMode {
		// 普通用户下载走持久配额队列；检查频率钳到等级下限。
		src.AutoDownload = 1
		if tier != nil && src.SyncIntervalMinutes < tier.MinIntervalMin {
			src.SyncIntervalMinutes = tier.MinIntervalMin
		}
		if download {
			download = false // 用户端不立即下载视频文件
		}
	}
	// 勾选态即源级触发器初值：勾=1 开启自动下载，不勾=-1 明确关闭。
	// 否则源保持 0（跟随全局，默认开），出现"本次不下载、日后新视频仍被自动下载"的语义陷阱。
	if req.Download != nil && !userMode {
		if *req.Download {
			src.AutoDownload = 1
		} else {
			src.AutoDownload = -1
		}
	}
	// UP主源归档范围勾选（v10）：video/dynamic/dynamic_video/article；空=全部。
	if in.Type == resolver.TypeSpace && req.SpaceScope != "" {
		norm, ok := collector.ValidSpaceScope(req.SpaceScope)
		if !ok {
			errJSON(w, 400, errStr("space_scope 只能包含 video/dynamic/dynamic_video/article/bangumi"))
			return
		}
		src.SpaceScope = norm
	}
	if _, err := s.Deps.St.UpsertSource(src); err != nil {
		errJSON(w, 500, err)
		return
	}
	if in.Type == resolver.TypeVideo {
		if err := s.Deps.St.AddUserVideo(au.ID, in.ExtID); err != nil {
			errJSON(w, 500, err)
			return
		}
		if _, err := s.Deps.St.DB.Exec(`INSERT OR IGNORE INTO source_videos(source_id,bvid) VALUES(?,?)`, src.ID, in.ExtID); err != nil {
			errJSON(w, 500, err)
			return
		}
		if userMode {
			if _, err := s.Deps.St.RequestUserDownload(au.ID, in.ExtID, 1, false); err != nil {
				errJSON(w, 500, err)
				return
			}
		}
	}
	// 新添加补档优先执行（queue.new_add_first，默认开）：首次任务及其归档子任务
	// 先于普通排队任务执行，不抢占运行中任务；调度/重试按常规优先级入队。
	prio := 0
	if s.Deps.Cfg.View().Queue.NewAddFirst {
		prio = 1
	}
	jobType := "sync_source"
	payload := map[string]any{"source_id": src.ID, "download": download}
	if in.Type == resolver.TypeVideo && syncMode != "once" {
		jobType = "archive"
		payload["bvid"] = in.ExtID
	}
	jobID, err := s.Deps.Mgr.SubmitPrio(jobType, payload, prio)
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "type": string(in.Type), "ext_id": in.ExtID, "queued": true, "mode": syncMode, "job_id": jobID, "source_id": src.ID})
}

// ---- 源管理 ----

func (s *Server) handleListSources(w http.ResponseWriter, r *http.Request) {
	au := s.currentUser(r)
	var srcs []*store.Source
	var err error
	if au.Role == "user" {
		srcs, err = s.Deps.St.ListSourcesByUser(au.ID)
	} else {
		srcs, err = s.Deps.St.ListSources()
	}
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	if au.Role == "user" {
		if srcs == nil {
			srcs = []*store.Source{}
		}
		writeJSON(w, 200, srcs)
		return
	}
	// Keep scheduler timestamps separate from the video's first archive.
	var ids []string
	for _, src := range srcs {
		if src.Type == "video" {
			ids = append(ids, src.ExtID)
		}
	}
	videos, err := s.Deps.St.VideosByBvids(ids)
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	type sourceStatus struct {
		*store.Source
		FirstArchivedAt int64 `json:"first_archived_at,omitempty"`
	}
	out := make([]sourceStatus, len(srcs))
	for i, src := range srcs {
		out[i].Source = src
		if v := videos[src.ExtID]; src.Type == "video" && v != nil {
			out[i].FirstArchivedAt = v.FirstArchivedAt
		}
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleDeleteSource(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	au := s.currentUser(r)
	if au.Role == "user" {
		src, err := s.Deps.St.GetSource(id)
		if err != nil || src.UserID != au.ID {
			errJSON(w, 404, errStr("补档不存在"))
			return
		}
	}
	if err := s.Deps.St.DeleteSource(id); err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleSyncSource(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	jobID, err := s.Deps.Mgr.Submit("sync_source", map[string]any{"source_id": id})
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"job": jobID})
}

// ---- 视频库 ----

// handleListVideos 归档项目列表：{total 过滤后总数, counts 分状态计数, items 页内记录}。
// status=ok|gone|private；dl=1|0；q 模糊匹配 标题/简介/UP主/bvid（管理端语义；
// teriteri 站内搜索走 adapter 自己的 FTS 不受影响）；sort=title|pubdate|last_sync（默认 pubdate）
// + order=asc|desc；limit（≤100，默认 20）/offset 分页。
func (s *Server) handleListVideos(w http.ResponseWriter, r *http.Request) {
	qp := r.URL.Query()
	limit, _ := strconv.Atoi(qp.Get("limit"))
	offset, _ := strconv.Atoi(qp.Get("offset"))
	au := s.currentUser(r)
	var userID *int64
	if au.Role == "user" || qp.Get("scope") == "mine" {
		userID = &au.ID
	}
	items, total, err := s.Deps.St.ListVideosPageForUser(userID, qp.Get("status"), qp.Get("dl"), qp.Get("q"),
		qp.Get("sort"), qp.Get("order"), limit, offset)
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	if items == nil {
		items = []*store.VideoWithCounts{}
	}
	now := store.Now()
	ids := make([]string, 0, len(items))
	for _, v := range items {
		if v.Status == "ok" && v.Pubdate > 0 && now-v.Pubdate >= 30*86400 {
			ids = append(ids, v.Bvid)
		}
	}
	if history, err := s.Deps.St.CommentAdviceStats(ids, now); err == nil {
		for _, v := range items {
			v.SyncAdvice = store.SuggestCommentSync(&v.Video, history[v.Bvid], now)
		}
	}
	for _, v := range items {
		v.WatchURL = s.teriteriVideoURL(r, v.Bvid)
		if au.Role == "user" {
			v.LocalPath = ""
			v.SourceID = 0
			v.DownloadRequest, _ = s.Deps.St.UserDownload(au.ID, v.Bvid)
		}
	}
	counts, err := s.Deps.St.VideoStatusCountsForUser(userID)
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"total": total, "counts": counts, "items": items})
}

func (s *Server) handleVideoDetail(w http.ResponseWriter, r *http.Request) {
	if s.currentUser(r).Role == "user" {
		s.handlePersonalVideo(w, r)
		return
	}
	bvid := r.PathValue("bvid")
	v, err := s.Deps.St.GetVideo(bvid)
	if err != nil {
		errJSON(w, 404, err)
		return
	}
	pages, _ := s.Deps.St.ListPages(bvid)
	stats, _ := s.Deps.St.ListStats(bvid)
	subs, _ := s.Deps.St.ListSubtitles(bvid, 0)
	tags, _ := s.Deps.St.VideoTags(bvid)
	summaries, _ := s.Deps.St.ListSummaries(bvid)
	vis, del, _ := s.Deps.St.CountCommentsByStatus(bvid)
	// 分区名显示兜底：tname 尚未随同步自愈时，用本地分区表按 tid 解析（仅展示，不回写）。
	if v.Tname == "" && v.Tid != 0 {
		if name := bilicats.Name(int(v.Tid)); name != "" {
			v.Tname = name
		}
	}
	model, summary, outline, conclErr := s.Deps.St.GetAIConclusion(bvid)
	// 观看渠道定位（本体只管状态；播放交给 teriteri / 媒体库）
	mediaRel := ""
	if v.LocalPath != "" {
		mediaRel = "/media/" + filepath.ToSlash(v.LocalPath)
	}
	var source any
	if v.SourceID > 0 {
		if src, err := s.Deps.St.GetSource(v.SourceID); err == nil {
			source = src
		}
	}
	collectionStatus, auditErr := s.Deps.St.CollectionStatuses(bvid)
	if auditErr != nil {
		errJSON(w, 503, fmt.Errorf("collection status unavailable: %w", auditErr))
		return
	}
	collectionRuns, auditErr := s.Deps.St.CollectionRuns(bvid, 20)
	if auditErr != nil {
		errJSON(w, 503, fmt.Errorf("collection history unavailable: %w", auditErr))
		return
	}
	assetRecords, _ := s.Deps.St.Assets(bvid)
	files := s.videoLinks(r, v, pages)
	s.describeFiles(files, pages, assetRecords)
	pageHistory, _ := s.Deps.St.ListPageHistory(bvid)
	adviceHistory, _ := s.Deps.St.CommentAdviceStats([]string{bvid}, store.Now())
	writeJSON(w, 200, map[string]any{
		"video": v, "pages": pages, "stats_history": stats, "collection_status": collectionStatus, "collection_runs": collectionRuns, "assets": assetRecords, "page_history": pageHistory,
		"media_url": mediaRel, "source": source,
		"file_links":  files,
		"sync_advice": store.SuggestCommentSync(v, adviceHistory[bvid], store.Now()),
		"subtitles":   subs, "tags": tags, "summaries": summaries,
		"comments": map[string]int{"visible": vis, "deleted": del},
		"ai_conclusion": func() any {
			if conclErr != nil {
				return nil
			}
			return map[string]string{"model": model, "summary": summary, "outline": outline, "origin": "bilibili:ai-conclusion"}
		}(),
	})
}

func (s *Server) handleArchiveVideo(w http.ResponseWriter, r *http.Request) {
	bvid := r.PathValue("bvid")
	var body struct {
		Download   *bool `json:"download"`
		ConfirmHot bool  `json:"confirm_hot"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	dl := s.Deps.Cfg.View().Download.AutoDownload
	if body.Download != nil {
		dl = *body.Download
	}
	// 热门视频二次确认：按库内最新统计判定（重同步重拉评论同样耗时）
	if !body.ConfirmHot {
		if stats, err := s.Deps.St.ListStats(bvid); err == nil && len(stats) > 0 {
			last := stats[len(stats)-1]
			if reason := s.hotReason(last.View, last.Reply); reason != "" {
				writeJSON(w, 200, map[string]any{
					"need_confirm": true, "reason": reason,
					"view": last.View, "reply": last.Reply,
				})
				return
			}
		}
	}
	jobID, err := s.Deps.Mgr.Submit("archive", map[string]any{"bvid": bvid, "download": dl})
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"job": jobID})
}

func (s *Server) handleDownloadVideo(w http.ResponseWriter, r *http.Request) {
	if s.currentUser(r).Role == "user" {
		s.handlePersonalDownload(w, r)
		return
	}
	bvid := r.PathValue("bvid")
	jobID, err := s.Deps.Mgr.Submit("download", map[string]any{"bvid": bvid})
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"job": jobID})
}

// handleVideoCard 快速预览卡片 PNG（derived 层缓存，?refresh=1 强制重渲染，
// ?download=1 以附件形式下发，方便日后分享功能直接取用）。
func (s *Server) handleVideoCard(w http.ResponseWriter, r *http.Request) {
	if s.Deps.Card == nil {
		errJSON(w, 500, errStr("卡片生成器未初始化"))
		return
	}
	bvid := r.PathValue("bvid")
	if _, err := s.Deps.St.GetVideo(bvid); err != nil {
		errJSON(w, 404, err)
		return
	}
	if r.URL.Query().Get("refresh") == "1" || !s.Deps.Card.Exists(bvid) {
		if _, err := s.Deps.Card.RenderToFile(r.Context(), bvid); err != nil {
			errJSON(w, 500, err)
			return
		}
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-cache")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=card-%s.png", bvid))
	}
	http.ServeFile(w, r, s.Deps.Card.PathFor(bvid))
}

func (s *Server) handleCommentSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, 200, map[string]any{"query": "", "total": 0, "hits": []any{}})
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	hits, err := s.Deps.St.SearchCommentsFull(q, r.URL.Query().Get("status"), limit)
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	if hits == nil {
		hits = []*store.CommentHit{}
	}
	writeJSON(w, 200, map[string]any{"query": q, "total": len(hits), "hits": hits})
}

// ---- 任务 ----

func (s *Server) handleJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(orDefaultStr(q.Get("limit"), "100"))
	var states []string
	if st := q.Get("state"); st != "" {
		states = strings.Split(st, ",")
	}
	if q.Has("id") {
		id, err := strconv.ParseInt(q.Get("id"), 10, 64)
		if err != nil || id <= 0 {
			errJSON(w, 400, errStr("无效任务编号"))
			return
		}
		j, err := s.Deps.St.GetJob(id)
		if err != nil {
			errJSON(w, 404, errStr("任务记录不可用"))
			return
		}
		result := []*store.Job{j}
		// A one-time scan may finish before its video worker starts.
		if bv := q.Get("bvid"); bv != "" && j.Type == "sync_source" && j.State == "done" {
			var child int64
			err = s.Deps.St.DB.QueryRow(`SELECT coalesce(min(id),0) FROM jobs
				WHERE id>? AND type IN ('archive','download') AND json_valid(payload_json)
				AND json_extract(payload_json,'$.bvid')=?
				AND (type='download' OR json_extract(payload_json,'$.source_id')=json_extract(?,'$.source_id'))`, id, bv, j.PayloadJSON).Scan(&child)
			if err != nil {
				errJSON(w, 500, err)
				return
			}
			if child > 0 {
				if item, e := s.Deps.St.GetJob(child); e == nil {
					result = append(result, item)
				}
			}
		}
		writeJSON(w, 200, result)
		return
	}
	jl, err := s.Deps.St.ListJobs(limit, states)
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	if jl == nil {
		jl = []*store.Job{}
	}
	// 任务来源读时解析（零 schema 变更）：source_id→源标题、bvid→视频标题，
	// 同请求内缓存避免重复查询。
	srcCache := map[int64]*store.Source{}
	vidCache := map[string]*store.Video{}
	out := make([]map[string]any, 0, len(jl))
	for _, j := range jl {
		raw, merr := json.Marshal(j)
		var m map[string]any
		if merr == nil {
			_ = json.Unmarshal(raw, &m)
		} else {
			m = map[string]any{}
		}
		m["source"] = s.jobSource(j, srcCache, vidCache)
		out = append(out, m)
	}
	writeJSON(w, 200, out)
}

// jobSource 任务来源标签：哪个 UP主/收藏夹/合集/系列/单视频/系统。
func (s *Server) jobSource(j *store.Job, srcCache map[int64]*store.Source, vidCache map[string]*store.Video) string {
	var p struct {
		Bvid     string `json:"bvid"`
		SourceID int64  `json:"source_id"`
	}
	_ = json.Unmarshal([]byte(j.PayloadJSON), &p)
	src := func(id int64) *store.Source {
		if id <= 0 {
			return nil
		}
		if v, ok := srcCache[id]; ok {
			return v
		}
		v, err := s.Deps.St.GetSource(id)
		if err != nil {
			v = nil
		}
		srcCache[id] = v
		return v
	}
	switch j.Type {
	case "sync_source":
		if p.SourceID == 0 {
			return "全部监控源"
		}
		sr := src(p.SourceID)
		if sr == nil {
			return "源 #" + strconv.FormatInt(p.SourceID, 10) + "（已删除）"
		}
		name := map[string]string{"space": "UP主", "favlist": "收藏夹", "season": "合集", "series": "系列", "video": "单视频"}[sr.Type]
		if name == "" {
			name = sr.Type
		}
		return name + "：" + sr.Title
	case "archive", "download", "touch_stats":
		label := "系统任务"
		if p.Bvid != "" {
			var v *store.Video
			if vv, ok := vidCache[p.Bvid]; ok {
				v = vv
			} else {
				v, _ = s.Deps.St.GetVideo(p.Bvid)
				vidCache[p.Bvid] = v
			}
			if v != nil && v.Title != "" {
				r := []rune(v.Title)
				if len(r) > 24 {
					r = r[:24]
				}
				label = "视频：" + string(r)
			} else {
				label = "视频 " + p.Bvid + "（未归档）"
			}
			if sr := src(p.SourceID); sr != nil {
				label += " · 来自 " + sr.Title
			}
		}
		return label
	case "sync_stats_all":
		return "全库统计"
	case "fetch_images":
		return "全库图片补档"
	case "fetch_levels":
		return "全库等级补档"
	}
	return "系统任务"
}

func (s *Server) handleSyncNow(w http.ResponseWriter, _ *http.Request) {
	srcs, err := s.Deps.St.ListSources()
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	n := 0
	for _, src := range srcs {
		if src.Watch {
			if _, err := s.Deps.Mgr.Submit("sync_source", map[string]any{"source_id": src.ID}); err == nil {
				n++
			}
		}
	}
	writeJSON(w, 200, map[string]any{"queued": n})
}

// ---- 配置（脱敏） ----

// configPayload GET/PATCH config 共用的响应形状（login 由 GET 单独附加）。
func configPayload(c *config.Config) map[string]any {
	c = c.View()
	return map[string]any{
		"data_dir": c.DataDir, "listen": c.Listen,
		"quality": c.Download.Quality, "qualities": c.Download.Qualities,
		"audio_qualities": c.Download.AudioQualities,
		"concurrency":     c.Download.Concurrency,
		"segments":        c.Download.Segments,
		"allow_hevc":      c.Download.AllowHEVC,
		"allow_av1":       c.Download.AllowAV1, "allow_4k": c.Download.Allow4K,
		"multi_user_enabled": c.Admin.MultiUserEnabled,
		"auto_download":      c.Download.AutoDownload,
		"download_danmaku":   c.Download.DownloadDanmaku,
		"comments_max":       c.Collector.CommentsMax, "sub_replies_max": c.Collector.SubRepliesMax,
		"full_resync_comments": c.Collector.FullResyncComments,
		"avatar_scope":         c.Collector.AvatarScope,
		"comment_concurrency":  c.Collector.CommentConcurrency,
		"comment_full_hours":   c.Collector.CommentFullHours,
		"sync_default_minutes": c.Collector.SyncDefaultMinutes,
		"stats_resync_hours":   c.Collector.StatsResyncHours,
		"hot_video_views":      c.Collector.HotVideoViews, "hot_video_replies": c.Collector.HotVideoReplies,
		"adaptive_sync": c.Collector.AdaptiveSync,
		"new_add_first": c.Queue.NewAddFirst,
		"stall_minutes": c.Queue.StallMinutes,
		"min_req_ms":    c.Bilibili.MinReqMs,
		"media_enabled": c.Media.Enabled, "media_layout": c.Media.Layout, "media_root": c.Media.Root,
		"media_servers":   publicMediaServers(c.Media.Servers),
		"media_link_mode": c.Media.LinkMode, "media_public_url": c.Media.PublicURL,
		"teriteri_enabled": c.Teriteri.Enabled,
		"frontend_url":     c.Teriteri.FrontendURL,
		"plugins_enabled":  c.Plugins.Enabled, "plugins_dir": c.Plugins.Dir,
	}
}

func (s *Server) handleConfig(w http.ResponseWriter, _ *http.Request) {
	p := configPayload(s.Deps.Cfg)
	p["environment_controlled"] = settingSources()
	p["pending_restart"] = s.Deps.Cfg.RestartRequired()
	p["effective_startup"] = s.Deps.Cfg.EffectiveStartup()
	if s.Deps.St != nil {
		_, revision, err := s.Deps.St.RuntimeSettings()
		if err == nil {
			p["settings_revision"] = revision
			w.Header().Set("ETag", fmt.Sprintf(`"%d"`, revision))
		}
	}
	p["login"] = s.Deps.API.CachedLogin(reqCtx())
	writeJSON(w, 200, p)
}

// handlePatchConfig 更新运行配置（设置页）。全部字段可选、先全量校验后提交；
// 提交后 Normalize+Validate，再写回配置文件（.bak 备份，路径未知时仅改内存）。
// min_req_ms / teriteri_enabled / concurrency 等组件启动时捕获的项需重启完全生效。
func (s *Server) handlePatchConfig(w http.ResponseWriter, r *http.Request) {
	var c *config.Config
	var req settingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		errJSON(w, 400, err)
		return
	}
	// ---- 先校验后提交：任何非法值直接 400，不产生半套变更 ----
	bad := func(msg string) { errJSON(w, 400, errStr(msg)) }
	if req.SyncDefaultMinutes != nil && *req.SyncDefaultMinutes < 0 {
		bad("sync_default_minutes 不能为负")
		return
	}
	if req.StatsResyncHours != nil && *req.StatsResyncHours < 0 {
		bad("stats_resync_hours 不能为负")
		return
	}
	if req.CommentsMax != nil && *req.CommentsMax < 0 {
		bad("comments_max 不能为负")
		return
	}
	if req.SubRepliesMax != nil && *req.SubRepliesMax < 0 {
		bad("sub_replies_max 不能为负")
		return
	}
	if req.CommentConcurrency != nil && (*req.CommentConcurrency < 1 || *req.CommentConcurrency > 4) {
		bad("comment_concurrency 必须在 1 到 4 之间")
		return
	}
	if req.CommentFullHours != nil && (*req.CommentFullHours < 0 || *req.CommentFullHours > 8760) {
		bad("comment_full_hours 必须在 0 到 8760 小时之间")
		return
	}
	if req.HotVideoViews != nil && *req.HotVideoViews < 0 {
		bad("hot_video_views 不能为负")
		return
	}
	if req.HotVideoReplies != nil && *req.HotVideoReplies < 0 {
		bad("hot_video_replies 不能为负")
		return
	}
	if req.Concurrency != nil && *req.Concurrency < 1 {
		bad("concurrency 至少为 1")
		return
	}
	if req.Segments != nil && *req.Segments < 1 {
		bad("segments 至少为 1")
		return
	}
	if req.MinReqMs != nil && *req.MinReqMs < 0 {
		bad("min_req_ms 不能为负")
		return
	}
	if req.MediaLayout != nil && !oneOf(*req.MediaLayout, "movie", "show", "collection") {
		bad("media_layout 必须是 movie/show/collection")
		return
	}
	if req.MediaLinkMode != nil && !oneOf(*req.MediaLinkMode, "auto", "symlink", "hardlink", "copy", "strm") {
		bad("media_link_mode 必须是 auto/symlink/hardlink/copy/strm")
		return
	}
	// ---- 提交 ----
	apply := func() {
		if req.StallMinutes != nil {
			c.Queue.StallMinutes = *req.StallMinutes
		}
		if req.SyncDefaultMinutes != nil {
			c.Collector.SyncDefaultMinutes = *req.SyncDefaultMinutes
		}
		if req.StatsResyncHours != nil {
			c.Collector.StatsResyncHours = *req.StatsResyncHours
		}
		if req.AdaptiveSync != nil {
			c.Collector.AdaptiveSync = *req.AdaptiveSync
		}
		if req.NewAddFirst != nil {
			c.Queue.NewAddFirst = *req.NewAddFirst
		}
		if req.CommentsMax != nil {
			c.Collector.CommentsMax = *req.CommentsMax
		}
		if req.SubRepliesMax != nil {
			c.Collector.SubRepliesMax = *req.SubRepliesMax
		}
		if req.FullResyncComments != nil {
			c.Collector.FullResyncComments = *req.FullResyncComments
		}
		if req.AvatarScope != nil {
			c.Collector.AvatarScope = *req.AvatarScope
		}
		if req.CommentConcurrency != nil {
			c.Collector.CommentConcurrency = *req.CommentConcurrency
		}
		if req.CommentFullHours != nil {
			c.Collector.CommentFullHours = *req.CommentFullHours
		}
		if req.HotVideoViews != nil {
			c.Collector.HotVideoViews = *req.HotVideoViews
		}
		if req.HotVideoReplies != nil {
			c.Collector.HotVideoReplies = *req.HotVideoReplies
		}
		if req.MultiUserEnabled != nil {
			c.Admin.MultiUserEnabled = *req.MultiUserEnabled
		}
		if req.AutoDownload != nil {
			c.Download.AutoDownload = *req.AutoDownload
		}
		if req.DownloadDanmaku != nil {
			c.Download.DownloadDanmaku = *req.DownloadDanmaku
		}
		if req.Concurrency != nil {
			c.Download.Concurrency = *req.Concurrency
		}
		if req.Segments != nil {
			c.Download.Segments = *req.Segments
		}
		if req.AllowHEVC != nil {
			c.Download.AllowHEVC = *req.AllowHEVC
		}
		if req.AllowAV1 != nil {
			c.Download.AllowAV1 = *req.AllowAV1
		}
		if req.Allow4K != nil {
			c.Download.Allow4K = *req.Allow4K
		}
		if req.Qualities != nil {
			c.Download.Qualities = *req.Qualities
		}
		if req.AudioQualities != nil {
			c.Download.AudioQualities = *req.AudioQualities
		}
		if req.MinReqMs != nil {
			c.Bilibili.MinReqMs = *req.MinReqMs
		}
		if req.MediaEnabled != nil {
			c.Media.Enabled = *req.MediaEnabled
		}
		if req.MediaLayout != nil {
			c.Media.Layout = *req.MediaLayout
		}
		if req.MediaLinkMode != nil {
			c.Media.LinkMode = *req.MediaLinkMode
		}
		if req.MediaPublicURL != nil {
			c.Media.PublicURL = strings.TrimSpace(*req.MediaPublicURL)
		}
		if req.TeriteriEnabled != nil {
			c.Teriteri.Enabled = *req.TeriteriEnabled
		}
		if req.FrontendURL != nil {
			c.Teriteri.FrontendURL = *req.FrontendURL
		}
	}
	var expected *int64
	if raw := r.Header.Get("If-Match"); raw != "" {
		v, err := strconv.ParseInt(strings.Trim(raw, `"`), 10, 64)
		if err != nil {
			errJSON(w, 400, err)
			return
		}
		expected = &v
	}
	keys := []string{}
	rv := reflect.ValueOf(req)
	rt := rv.Type()
	for i := 0; i < rv.NumField(); i++ {
		if !rv.Field(i).IsNil() {
			keys = append(keys, rt.Field(i).Tag.Get("setting"))
		}
	}
	var revision int64
	err := s.Deps.Cfg.Update(func(next *config.Config) error {
		c = next
		apply()
		if (req.Qualities != nil || req.Allow4K != nil) && !c.Download.Allow4K {
			for _, q := range c.Download.Qualities {
				if strings.EqualFold(strings.TrimSpace(q), "4k") {
					return errStr("请开启 4K 超清，或取消白名单中的 4K 档位")
				}
			}
		}
		c.Normalize()
		if err := c.Validate(); err != nil {
			return err
		}
		values, err := c.Values(keys)
		if err != nil {
			return err
		}
		if s.Deps.St != nil {
			revision, err = s.Deps.St.SaveRuntimeSettings(values, expected)
			if err != nil && !errors.Is(err, store.ErrSettingsConflict) {
				return fmt.Errorf("%w: %v", store.ErrSettingsUnavailable, err)
			}
			return err
		}
		return nil
	})
	if err != nil {
		code := 400
		if errors.Is(err, store.ErrSettingsConflict) {
			code = 409
		} else if errors.Is(err, store.ErrSettingsUnavailable) {
			code = 503
		}
		errJSON(w, code, err)
		return
	}
	payload := configPayload(s.Deps.Cfg)
	payload["environment_controlled"] = settingSources()
	payload["pending_restart"] = s.Deps.Cfg.RestartRequired()
	payload["effective_startup"] = s.Deps.Cfg.EffectiveStartup()
	payload["settings_revision"] = revision
	w.Header().Set("ETag", fmt.Sprintf(`"%d"`, revision))
	writeJSON(w, 200, payload)

}

func oneOf(v string, allowed ...string) bool {
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}

// ---- 扫码登录 ----

func (s *Server) handleLoginQR(w http.ResponseWriter, _ *http.Request) {
	qr, err := s.Deps.API.QRGenerate(reqCtx())
	if err != nil {
		errJSON(w, 502, err)
		return
	}
	png, err := qrPNG(qr.URL)
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]string{"url": qr.URL, "key": qr.QRCodeKey, "png_base64": png})
}

func (s *Server) handleLoginPoll(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	res, err := s.Deps.API.QRPoll(reqCtx(), key)
	if err != nil {
		errJSON(w, 502, err)
		return
	}
	if res.Code == 0 {
		if err := s.Deps.API.SaveCookies(s.Deps.Cfg.View().CookiePath()); err != nil {
			errJSON(w, 500, err)
			return
		}
		biliapi.ResetLoginCache()
	}
	isLogin := false
	if res.Code == 0 {
		isLogin, _ = s.Deps.API.NavIsLogin(reqCtx())
	}
	writeJSON(w, 200, map[string]any{"code": res.Code, "message": res.Message, "url": res.URL, "is_login": isLogin})
}

// ---- 插件 ----

func (s *Server) handlePlugins(w http.ResponseWriter, _ *http.Request) {
	rows, err := s.Deps.St.ListPlugins()
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	if rows == nil {
		rows = []*store.PluginRow{}
	}
	writeJSON(w, 200, rows)
}

func (s *Server) handlePluginsReload(w http.ResponseWriter, _ *http.Request) {
	if err := s.Deps.Bus.Reload(); err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]int{"loaded": len(s.Deps.Bus.Manifests())})
}

func (s *Server) handlePluginEnabled(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		errJSON(w, 400, err)
		return
	}
	if err := s.Deps.St.SetPluginEnabled(id, body.Enabled); err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---- 媒体库桥 / 关系网 ----

func (s *Server) handleMediaRebuild(w http.ResponseWriter, _ *http.Request) {
	if !s.Deps.Cfg.View().Media.Enabled {
		errJSON(w, 400, errStr("媒体库桥未启用（media.enabled）"))
		return
	}
	res, err := s.Deps.Med.RebuildAll()
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, res)
}

// handleImagesBackfill 入队全库图片补档（封面/头像本地化，幂等）。
func (s *Server) handleImagesBackfill(w http.ResponseWriter, _ *http.Request) {
	jobID, err := s.Deps.Mgr.Submit("fetch_images", map[string]any{})
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"job": jobID})
}

// handleTracks 跟踪列表：{total 过滤后总数, counts 分状态计数, items 页内记录（新→旧）}。
// state=queued|done|failed 过滤；q 模糊匹配 标题/UP主/bvid；limit（≤100，默认 20）/offset 分页。
func (s *Server) handleTracks(w http.ResponseWriter, r *http.Request) {
	qp := r.URL.Query()
	limit, _ := strconv.Atoi(qp.Get("limit"))
	offset, _ := strconv.Atoi(qp.Get("offset"))
	items, total, err := s.Deps.St.ListTracksPage(qp.Get("state"), qp.Get("q"), limit, offset)
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	if items == nil {
		items = []*store.Track{}
	}
	counts, err := s.Deps.St.TrackStateCounts()
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"total": total, "counts": counts, "items": items})
}

// handleLoginStatus 当前 B 站登录账号资料（nav）。
func (s *Server) handleLoginStatus(w http.ResponseWriter, r *http.Request) {
	acc, err := s.Deps.API.NavAccount(r.Context())
	if err != nil {
		// nav 失败按未登录呈现，不炸页面
		writeJSON(w, 200, map[string]any{"logged_in": false, "error": err.Error()})
		return
	}
	vipLabel := ""
	if acc.VipStatus == 1 {
		if acc.VipType == 2 {
			vipLabel = "年度大会员"
		} else {
			vipLabel = "月度大会员"
		}
	}
	writeJSON(w, 200, map[string]any{
		"logged_in": acc.IsLogin, "mid": acc.Mid, "uname": acc.Uname,
		"face": acc.Face, "level": acc.Level,
		"vip": acc.VipStatus == 1, "vip_label": vipLabel,
		"coin": acc.Coin, "current_exp": acc.CurrentExp,
	})
}

// handleLoginLogout 登出：通知 B 站注销 + 清空本机 cookie 文件与内存态。
func (s *Server) handleLoginLogout(w http.ResponseWriter, r *http.Request) {
	if err := s.Deps.API.Logout(r.Context()); err != nil {
		errJSON(w, 500, err)
		return
	}
	if err := s.Deps.API.SaveCookies(s.Deps.Cfg.View().CookiePath()); err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// handleLoginAvatar 登录账号头像代理：B 站图床对第三方 Referer 返回 403，须服务端转发。
func (s *Server) handleLoginAvatar(w http.ResponseWriter, r *http.Request) {
	acc, err := s.Deps.API.NavAccount(r.Context())
	if err != nil || !acc.IsLogin || acc.Face == "" {
		http.NotFound(w, r)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, acc.Face, nil)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	req.Header.Set("User-Agent", s.Deps.API.UserAgent())
	req.Header.Set("Referer", "https://www.bilibili.com/")
	resp, err := s.Deps.API.HTTPClient().Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		http.NotFound(w, r)
		return
	}
	defer resp.Body.Close()
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	_, _ = io.Copy(w, resp.Body)
}

// handleMediaServersStatus 第三方媒体库在线状态（并发探测，3s 超时）。
func (s *Server) handleMediaServersStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.mediaServerStatuses(r.Context()))
}

// handleLevelsBackfill 入队等级补档（评论快照回填+UP主等级，幂等）。
func (s *Server) handleLevelsBackfill(w http.ResponseWriter, _ *http.Request) {
	jobID, err := s.Deps.Mgr.Submit("fetch_levels", map[string]any{})
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"job": jobID})
}

func (s *Server) handleListLibraries(w http.ResponseWriter, r *http.Request) {
	libs, err := s.Deps.St.ListMediaLibraries()
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	rows := make([]map[string]any, 0, len(libs))
	for _, lib := range libs {
		b, _ := json.Marshal(lib)
		row := map[string]any{}
		_ = json.Unmarshal(b, &row)
		p, err := filepath.Abs(lib.RootPath)
		st, statErr := os.Stat(p)
		row["local_path"] = p
		row["can_open"] = err == nil && statErr == nil && st.IsDir() && localBrowser(r)
		rows = append(rows, row)
	}
	writeJSON(w, 200, rows)
}

func (s *Server) handleCreateLibrary(w http.ResponseWriter, r *http.Request) {
	var l store.MediaLibrary
	if err := json.NewDecoder(r.Body).Decode(&l); err != nil {
		errJSON(w, 400, err)
		return
	}
	if l.Name == "" || l.RootPath == "" {
		errJSON(w, 400, errStr("name 与 root_path 必填"))
		return
	}
	libs, err := s.Deps.St.ListMediaLibraries()
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	if err = media.ValidateRoot(s.Deps.Cfg.View().DataDir, &l, libs); err != nil {
		errJSON(w, 400, err)
		return
	}
	l.CreatedAt = store.Now()
	id, err := s.Deps.St.UpsertMediaLibrary(&l)
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"id": id})
}

func (s *Server) handlePatchLibrary(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	l, err := s.Deps.St.GetMediaLibrary(id)
	if err != nil {
		errJSON(w, 404, err)
		return
	}
	var req struct {
		Name           *string `json:"name"`
		RootPath       *string `json:"root_path"`
		Layout         *string `json:"layout"`
		LinkMode       *string `json:"link_mode"`
		MetadataFormat *string `json:"metadata_format"`
		MatchRules     *string `json:"match_rules"`
		Enabled        *bool   `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		errJSON(w, 400, err)
		return
	}
	if req.Name != nil {
		l.Name = *req.Name
	}
	if req.RootPath != nil {
		l.RootPath = *req.RootPath
	}
	if req.Layout != nil {
		l.Layout = *req.Layout
	}
	if req.LinkMode != nil {
		l.LinkMode = *req.LinkMode
	}
	if req.MetadataFormat != nil {
		l.MetadataFormat = *req.MetadataFormat
	}
	if req.MatchRules != nil {
		l.MatchRules = *req.MatchRules
	}
	if req.Enabled != nil {
		l.Enabled = *req.Enabled
	}
	libs, listErr := s.Deps.St.ListMediaLibraries()
	if listErr != nil {
		errJSON(w, 500, listErr)
		return
	}
	if err = media.ValidateRoot(s.Deps.Cfg.View().DataDir, l, libs); err != nil {
		errJSON(w, 400, err)
		return
	}
	if _, err := s.Deps.St.UpsertMediaLibrary(l); err != nil {
		errJSON(w, 500, err)
		return
	}
	if values, _, err := s.Deps.St.RuntimeSettings(); err == nil {
		_ = s.Deps.Cfg.Update(func(next *config.Config) error { return next.ApplyOverrides(values) })
	}
	writeJSON(w, 200, l)
}

func (s *Server) handleDeleteLibrary(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := s.Deps.St.DeleteMediaLibrary(id); err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleLibraryRebuild(w http.ResponseWriter, r *http.Request) {
	if !s.Deps.Cfg.View().Media.Enabled {
		errJSON(w, 400, errStr("媒体库桥未启用"))
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		errJSON(w, 400, errStr("无效媒体库"))
		return
	}
	res, err := s.Deps.Med.RebuildLibrary(id)
	if errors.Is(err, store.ErrNotFound) {
		errJSON(w, 404, errStr("媒体库不存在或未启用"))
		return
	}
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) handleRelations(w http.ResponseWriter, r *http.Request) {
	t := r.PathValue("type")
	id := r.PathValue("id")
	rels, err := s.Deps.St.ListRelations(t, id)
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	if rels == nil {
		rels = []*store.Relation{}
	}
	writeJSON(w, 200, rels)
}

// ---- 辅助 ----

func reqCtx() context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	_ = cancel // 短生命周期请求，进程退出时自然回收
	return ctx
}

func orDefaultStr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func errStr(msg string) error { return &simpleErr{msg} }

type simpleErr struct{ msg string }

func (e *simpleErr) Error() string { return e.msg }

// handleSimilarVideos 基于插件生成的向量做余弦相似检索（联想搜索/关系网数据源）。
func (s *Server) handleSimilarVideos(w http.ResponseWriter, r *http.Request) {
	bvid := r.PathValue("bvid")
	model := strings.TrimSpace(r.URL.Query().Get("model"))
	if model == "" {
		if err := s.Deps.St.DB.QueryRow(`SELECT COALESCE((SELECT model FROM embeddings WHERE entity_type='video' AND entity_id=? AND model<>'' ORDER BY created_at DESC,id DESC LIMIT 1),'')`, bvid).Scan(&model); err != nil {
			errJSON(w, 500, err)
			return
		}
	}
	if model == "" {
		writeJSON(w, 200, map[string]any{"items": []any{}, "note": "尚无可用向量模型"})
		return
	}
	emb, err := s.Deps.St.ListVideoEmbeddings(model)
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	base, ok := emb[bvid]
	if !ok {
		writeJSON(w, 200, map[string]any{"note": "该视频尚无向量（需要 ai-search 插件生成）", "items": []any{}})
		return
	}
	s.writeVectorMatches(w, bvid, model, base, emb)
}

func (s *Server) writeVectorMatches(w http.ResponseWriter, bvid, model string, base []float32, emb map[string][]float32) {
	type item struct {
		Bvid  string  `json:"bvid"`
		Title string  `json:"title"`
		Score float64 `json:"score"`
	}
	items := []item{}
	for id, vec := range emb {
		if id == bvid || len(vec) != len(base) {
			continue
		}
		var dot, na, nb float64
		for i := range base {
			dot += float64(base[i]) * float64(vec[i])
			na += float64(base[i]) * float64(base[i])
			nb += float64(vec[i]) * float64(vec[i])
		}
		if na == 0 || nb == 0 {
			continue
		}
		score := dot / (sqrtF(na) * sqrtF(nb))
		items = append(items, item{Bvid: id, Score: score})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Score == items[j].Score {
			return items[i].Bvid < items[j].Bvid
		}
		return items[i].Score > items[j].Score
	})
	limit := 10
	out := items[:0]
	for i, it := range items {
		if i >= limit {
			break
		}
		if v, err := s.Deps.St.GetVideo(it.Bvid); err == nil {
			it.Title = v.Title
		}
		out = append(out, it)
	}
	writeJSON(w, 200, map[string]any{"items": out, "model": model})
}

func sqrtF(f float64) float64 { return math.Sqrt(f) }

// handlePatchSource 更新源的同步策略（nil 字段保持不变）。
func (s *Server) handlePatchSource(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	src, err := s.Deps.St.GetSource(id)
	if err != nil {
		errJSON(w, 404, err)
		return
	}
	var req struct {
		Watch               *bool   `json:"watch"`
		SyncMode            *string `json:"sync_mode"`
		IntervalMin         *int    `json:"interval_minutes"`
		IntervalCommentsMin *int    `json:"interval_comments"`
		IntervalDanmakuMin  *int    `json:"interval_danmaku"`
		IntervalSubsMin     *int    `json:"interval_subtitles"`
		AutoDownload        *int    `json:"auto_download"` // 1开/-1关/0跟随全局
		SpaceScope          *string `json:"space_scope"`   // UP主源归档范围
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		errJSON(w, 400, err)
		return
	}
	au := s.currentUser(r)
	userMode := au.Role == "user"
	if userMode && src.UserID != au.ID {
		errJSON(w, 404, errStr("补档不存在"))
		return
	}
	if userMode {
		req.SyncMode, req.IntervalCommentsMin, req.IntervalDanmakuMin, req.IntervalSubsMin = nil, nil, nil, nil
		req.AutoDownload, req.SpaceScope = nil, nil
	}
	if req.Watch != nil {
		src.Watch = *req.Watch
	}
	if req.SyncMode != nil {
		if *req.SyncMode != "once" && *req.SyncMode != "interval" {
			errJSON(w, 400, errStr("sync_mode 只能是 once 或 interval"))
			return
		}
		src.SyncMode = *req.SyncMode
		if *req.SyncMode == "interval" {
			src.Watch = true // 切回周期模式时恢复监控
		}
	}
	if req.IntervalMin != nil {
		src.SyncIntervalMinutes = *req.IntervalMin
	}
	if req.IntervalCommentsMin != nil {
		src.IntervalCommentsMin = *req.IntervalCommentsMin
	}
	if req.IntervalDanmakuMin != nil {
		src.IntervalDanmakuMin = *req.IntervalDanmakuMin
	}
	if req.IntervalSubsMin != nil {
		src.IntervalSubsMin = *req.IntervalSubsMin
	}
	if userMode {
		// 用户仅可改 监控开关 与 检查频率（钳到等级下限，注意在赋值后重写）；其余字段忽略
		if req.IntervalMin != nil {
			floor := 60
			if tier, err := s.Deps.St.GetTier(au.TierID); err == nil && tier.MinIntervalMin > 0 {
				floor = tier.MinIntervalMin
			}
			if *req.IntervalMin < floor {
				*req.IntervalMin = floor
			}
			src.SyncIntervalMinutes = *req.IntervalMin
		}
		req.AutoDownload, req.SpaceScope = nil, nil
	}
	if req.AutoDownload != nil {
		if *req.AutoDownload != 0 && *req.AutoDownload != 1 && *req.AutoDownload != -1 {
			errJSON(w, 400, errStr("auto_download 只能是 1(开)/-1(关)/0(跟随全局)"))
			return
		}
		src.AutoDownload = *req.AutoDownload
	}
	if req.SpaceScope != nil {
		norm, ok := collector.ValidSpaceScope(*req.SpaceScope)
		if !ok {
			errJSON(w, 400, errStr("space_scope 只能包含 video/dynamic/dynamic_video/article/bangumi 或 none"))
			return
		}
		src.SpaceScope = norm
	}
	if _, err := s.Deps.St.UpsertSource(src); err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, src)
}

// handleResolve 纯本地解析输入类型（不打 B 站接口，供输入框实时识别）。
func (s *Server) handleResolve(w http.ResponseWriter, r *http.Request) {
	in, err := resolver.Parse(r.URL.Query().Get("input"))
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok": true, "type": string(in.Type), "ext_id": in.ExtID, "label": in.String(),
	})
}

// handleVideoComments 管理端评论明细（消失审计）：status 可选 visible/deleted/空=全部。
func (s *Server) handleVideoComments(w http.ResponseWriter, r *http.Request) {
	bvid := r.PathValue("bvid")
	q := r.URL.Query()
	status := q.Get("status")
	limit, _ := strconv.Atoi(orDefaultStr(q.Get("limit"), "200"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	list, err := s.Deps.St.ListComments(bvid, status, limit, offset)
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	if list == nil {
		list = []*store.Comment{}
	}
	writeJSON(w, 200, list)
}

// handleVideoDanmaku 管理端弹幕明细（消失审计）。
func (s *Server) handleVideoDanmaku(w http.ResponseWriter, r *http.Request) {
	bvid := r.PathValue("bvid")
	status := r.URL.Query().Get("status")
	pages, _ := s.Deps.St.ListPages(bvid)
	var out []*store.Danmaku
	for _, pg := range pages {
		rows, err := s.Deps.St.ListDanmaku(pg.Cid, status)
		if err != nil {
			errJSON(w, 500, err)
			return
		}
		out = append(out, rows...)
	}
	if out == nil {
		out = []*store.Danmaku{}
	}
	writeJSON(w, 200, out)
}

// handleJobRetry 重试失败/已完成任务（复制载荷重新入队）。
func (s *Server) handleJobRetry(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	j, err := s.Deps.St.GetJob(id)
	if err != nil {
		errJSON(w, 404, err)
		return
	}
	if j.Type == "user_download" {
		if !s.Deps.Cfg.View().Admin.MultiUserEnabled {
			errJSON(w, 403, errStr("多用户功能已关闭，无法重试用户下载"))
			return
		}
		var payload struct {
			RequestID int64 `json:"request_id"`
		}
		if err := json.Unmarshal([]byte(j.PayloadJSON), &payload); err != nil {
			errJSON(w, 400, err)
			return
		}
		var uid int64
		var bv string
		if err := s.Deps.St.DB.QueryRow("SELECT user_id,bvid FROM user_download_requests WHERE id=? AND state='failed'", payload.RequestID).Scan(&uid, &bv); err != nil {
			errJSON(w, 409, errStr("下载请求已更新或不再可重试"))
			return
		}
		if _, err := s.Deps.St.RequestUserDownload(uid, bv, j.Priority, true); err != nil {
			errJSON(w, 500, err)
			return
		}
		if err := s.Deps.Mgr.PumpUserDownloads(s.Deps.Cfg.View().DataDir); err != nil {
			errJSON(w, 500, err)
			return
		}
		req, err := s.Deps.St.UserDownload(uid, bv)
		if err != nil {
			errJSON(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]any{"job": req.JobID, "state": req.State})
		return
	}
	newID, err := s.Deps.Mgr.Submit(j.Type, json.RawMessage(j.PayloadJSON))
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"job": newID})
}

// handleLive 轻量实时指标（总览页 2s 轮询用，避免全表 count）。
func (s *Server) handleLive(w http.ResponseWriter, _ *http.Request) {
	type liveJob struct {
		ID       int64   `json:"id"`
		Type     string  `json:"type"`
		Progress float64 `json:"progress"`
		Detail   string  `json:"detail"`
	}
	var running, queued int
	_ = s.Deps.St.DB.QueryRow(`SELECT
		COALESCE(SUM(CASE WHEN state='running' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN state='queued' THEN 1 ELSE 0 END),0)
		FROM jobs`).Scan(&running, &queued)
	runningJobs := []liveJob{}
	if rows, err := s.Deps.St.ListJobs(8, []string{"running"}); err == nil {
		for _, j := range rows {
			runningJobs = append(runningJobs, liveJob{ID: j.ID, Type: j.Type, Progress: j.Progress, Detail: j.Detail})
		}
	}
	writeJSON(w, 200, map[string]any{
		"running": running, "queued": queued, "jobs": runningJobs,
		"download_bps": metrics.Download.BPS(), "upload_bps": metrics.Upload.BPS(),
		"download_total": metrics.Download.Total(), "upload_total": metrics.Upload.Total(),
	})
}

// handleSystemRes 系统/进程资源快照（总览页资源监控，前端 2s 轮询做差分与绘图）。
func (s *Server) handleSystemRes(w http.ResponseWriter, _ *http.Request) {
	snap, procs := sysres.ReadCached(8)
	writeJSON(w, 200, map[string]any{"snapshot": snap, "top": procs,
		"process_network": metrics.ReadNetwork(),
		"storage":         sysres.ReadStorageCached(s.Deps.Cfg.View().DataDir),
		"archive_storage": sysres.ReadArchiveStorageCached(s.Deps.Cfg.View().DataDir)})
}

// handleSourcePosts UP主源的动态/图文（专栏）归档列表（v10）。
func (s *Server) handleSourcePosts(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	src, err := s.Deps.St.GetSource(id)
	if err != nil {
		errJSON(w, 404, err)
		return
	}
	if src.Type != "space" {
		errJSON(w, 400, errStr("仅 UP主源有动态/专栏归档"))
		return
	}
	mid, _ := strconv.ParseInt(src.ExtID, 10, 64)
	q := r.URL.Query()
	kind := q.Get("kind") // dynamic | article | 空=全部
	includeDel := q.Get("deleted") == "1"
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	items, err := s.Deps.St.ListSpacePosts(mid, kind, includeDel, limit, offset)
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	vis, del, _ := s.Deps.St.CountSpacePosts(mid, kind)
	writeJSON(w, 200, map[string]any{"visible": vis, "deleted": del, "items": items})
}

// handleLogs 日志页实时尾随：after=上次收到的最大 seq；level 子串过滤 slog 行。
func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	after, _ := strconv.ParseUint(q.Get("after"), 10, 64)
	level := strings.ToUpper(q.Get("level"))
	lines, latest := logging.RingSnapshot(after, 1000)
	if level != "" {
		f := lines[:0]
		for _, l := range lines {
			if strings.Contains(l.Text, "level="+level) {
				f = append(f, l)
			}
		}
		lines = f
	}
	if lines == nil {
		lines = []logging.Line{}
	}
	writeJSON(w, 200, map[string]any{"latest": latest, "lines": lines})
}

// handleLogsExport 打包下载持久化日志文件：zip 流式输出，不在服务端拼出巨型文本。
// from/to 按文件名日期筛选（run 文件名含启动日期，跨天 run 用相邻天兜底）。
// level 过滤仅适用于页面实时尾随，文件级导出不按行过滤。
func (s *Server) handleLogsExport(w http.ResponseWriter, r *http.Request) {
	dir := logging.LogsDir()
	if dir == "" {
		errJSON(w, 404, errStr("服务日志未启用"))
		return
	}
	q := r.URL.Query()
	var fromDate, toDate time.Time
	if t, err := time.ParseInLocation("2006-01-02T15:04", q.Get("from"), time.Local); err == nil {
		fromDate = t
	} else if t, err := time.ParseInLocation("2006-01-02", q.Get("from"), time.Local); err == nil {
		fromDate = t
	}
	if t, err := time.ParseInLocation("2006-01-02T15:04", q.Get("to"), time.Local); err == nil {
		toDate = t
	} else if t, err := time.ParseInLocation("2006-01-02", q.Get("to"), time.Local); err == nil {
		toDate = t.AddDate(0, 0, 1)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	type candidate struct {
		name string
		mod  time.Time
	}
	var cands []candidate
	active := logging.ActiveLogFile()
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || (!strings.HasSuffix(name, ".log") && !strings.HasSuffix(name, ".log.gz")) {
			continue
		}
		day := logFileDay(name)
		if (!fromDate.IsZero() && day.Before(fromDate)) || (!toDate.IsZero() && day.After(toDate)) {
			continue
		}
		mod, _ := e.Info()
		var modT time.Time
		if mod != nil {
			modT = mod.ModTime()
		}
		if name != active && modT.IsZero() {
			continue
		}
		cands = append(cands, candidate{name, modT})
	}
	if len(cands) == 0 {
		errJSON(w, 404, errStr("所选范围内没有日志文件"))
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="bili-saver-logs-%s.zip"`, time.Now().Format("20060102-150405")))
	zw := zip.NewWriter(w)
	for _, c := range cands {
		full := filepath.Join(dir, c.name)
		f, err := os.Open(full)
		if err != nil {
			continue
		}
		var rd io.Reader = f
		var gz *gzip.Reader
		if strings.HasSuffix(c.name, ".gz") {
			gz, err = gzip.NewReader(f)
			if err != nil {
				f.Close()
				continue
			}
			rd = gz
		}
		hdr := &zip.FileHeader{Name: strings.TrimSuffix(c.name, ".gz"), Modified: c.mod}
		hdr.Method = zip.Deflate
		if entry, err := zw.CreateHeader(hdr); err == nil {
			_, _ = io.Copy(entry, rd)
		}
		if gz != nil {
			gz.Close()
		}
		f.Close()
	}
	_ = zw.Close()
}

// logFileDay 从日志文件名提取日期（service-YYYYMMDD-HHMMSS…），取不到返回零值。
func logFileDay(name string) time.Time {
	if m := regexp.MustCompile(`(\d{8})`).FindStringSubmatch(name); m != nil {
		t, err := time.ParseInLocation("20060102", m[1], time.Local)
		if err == nil {
			return t
		}
	}
	return time.Time{}
}

// handleRouteTest 路由预览：给定 bvid（优先，读真实分区/类型/标签）或手动
// tid+orientation，返回每个启用媒体库的命中情况（供媒体库管理页验证路由）。
// 路由仅作用于媒体库输出（Emby/Plex/Jellyfin/Kodi），teriteri 全量显示不受影响。
func (s *Server) handleRouteTest(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var v store.Video
	var tags []string
	if bvid := q.Get("bvid"); bvid != "" {
		got, err := s.Deps.St.GetVideo(bvid)
		if err != nil {
			errJSON(w, 404, errStr("未找到视频 "+bvid))
			return
		}
		v = *got
		if m, err := s.Deps.St.VideoTags(bvid); err == nil {
			tags = m["bilibili"]
		}
	} else {
		tid, _ := strconv.ParseInt(q.Get("tid"), 10, 64)
		v = store.Video{Bvid: q.Get("bvid"), Tid: tid, Tname: bilicats.Name(int(tid)), Orientation: q.Get("orientation")}
	}
	libs, err := s.Deps.St.ListMediaLibraries()
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	type libHit struct {
		Name    string `json:"name"`
		Matched bool   `json:"matched"`
	}
	out := make([]libHit, 0, len(libs))
	for _, lib := range libs {
		if !lib.Enabled {
			continue
		}
		out = append(out, libHit{Name: lib.Name, Matched: lib.Matches(&v, tags)})
	}
	writeJSON(w, 200, map[string]any{
		"bvid": v.Bvid, "tname": v.Tname, "orientation": v.Orientation,
		"tags": tags, "libraries": out,
	})
}

// ---- 多用户认证与管理（v11）----

// handleLogin 用户名密码登录，签发会话 cookie（HttpOnly，7 天）。
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		errJSON(w, 400, err)
		return
	}
	u, err := s.Deps.St.GetUserByUsername(strings.TrimSpace(req.Username))
	if err != nil || !u.Enabled || u.PassHash != store.HashPassword(req.Password, u.Salt) {
		errJSON(w, 401, errStr("用户名或密码错误"))
		return
	}
	if u.Role == "user" && !s.Deps.Cfg.View().Admin.MultiUserEnabled {
		errJSON(w, 403, errStr("多用户功能已关闭，仅管理员可登录"))
		return
	}
	token, err := s.Deps.St.CreateSession(u.ID)
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: "bs_sess", Value: token, Path: "/", HttpOnly: true,
		MaxAge: 7 * 24 * 3600, SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, 200, map[string]any{"username": u.Username, "role": u.Role})
}

// handleLogout 注销会话。
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if ck, err := r.Cookie("bs_sess"); err == nil {
		s.Deps.St.DeleteSession(ck.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: "bs_sess", Value: "", Path: "/", MaxAge: -1})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// handleMe 当前登录身份与配额状态（供前端角色渲染与“我的补档”提示）。
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	au := s.currentUser(r)
	if au.Role == "" {
		errJSON(w, 401, errStr("未登录"))
		return
	}
	out := map[string]any{"username": au.Name, "role": au.Role, "multi_user_enabled": s.Deps.Cfg.View().Admin.MultiUserEnabled}
	if u, err := s.Deps.St.GetUser(au.ID); err == nil {
		out["user_id"] = u.ID
		out["uid"] = u.ID
		out["avatar_url"] = u.AvatarURL
		out["created_at"] = u.CreatedAt
		out["tier_id"] = u.TierID
		if t, err := s.Deps.St.GetTier(u.TierID); err == nil {
			out["tier_name"] = t.Name
			out["max_daily_adds"] = t.MaxDailyAdds
			out["min_interval_minutes"] = t.MinIntervalMin
			out["max_daily_downloads"] = t.MaxDailyDownloads
		}
		if n, err := s.Deps.St.CountUserAddsToday(u.ID); err == nil {
			out["today_adds"] = n
		}
	}
	if quota, err := s.Deps.St.DownloadQuota(au.ID, store.Now()); err == nil {
		out["download_quota"] = quota
	}
	writeJSON(w, 200, out)
}

// requireAdmin 用户角色访问管理端点时统一 403（白名单兜底之外的防御）。
func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if s.currentUser(r).Role != "admin" {
		errJSON(w, 403, errStr("仅管理员可操作"))
		return false
	}
	return true
}

// handleListUsers 用户列表（含等级名与当日添加数）。
func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	us, err := s.Deps.St.ListUsers()
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	if us == nil {
		us = []*store.User{}
	}
	writeJSON(w, 200, us)
}

// handleCreateUser 创建普通用户。
func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		TierID   int64  `json:"tier_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		errJSON(w, 400, err)
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if len(req.Username) < 2 || len(req.Password) < 4 {
		errJSON(w, 400, errStr("用户名至少 2 位，密码至少 4 位"))
		return
	}
	if req.TierID <= 0 {
		if ts, err := s.Deps.St.ListTiers(); err == nil && len(ts) > 0 {
			req.TierID = ts[0].ID
		}
	}
	u, err := s.Deps.St.CreateUser(req.Username, req.Password, "user", req.TierID)
	if err != nil {
		errJSON(w, 400, errStr("创建失败（用户名可能已存在）: "+err.Error()))
		return
	}
	writeJSON(w, 200, u)
}

// handlePatchUser 改密码/等级/启用态。
func (s *Server) handlePatchUser(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var req struct {
		Password *string `json:"password"`
		TierID   *int64  `json:"tier_id"`
		Enabled  *bool   `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		errJSON(w, 400, err)
		return
	}
	if err := s.Deps.St.UpdateUser(id, req.Password, req.TierID, req.Enabled); err != nil {
		errJSON(w, 400, err)
		return
	}
	u, err := s.Deps.St.GetUser(id)
	if err != nil {
		errJSON(w, 404, err)
		return
	}
	writeJSON(w, 200, u)
}

// handleDeleteUser 删除用户（名下补档转归管理员）。
func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := s.Deps.St.DeleteUser(id); err != nil {
		errJSON(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// handleListTiers 等级列表。
func (s *Server) handleListTiers(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ts, err := s.Deps.St.ListTiers()
	if err != nil {
		errJSON(w, 500, err)
		return
	}
	if ts == nil {
		ts = []*store.UserTier{}
	}
	writeJSON(w, 200, ts)
}

// handleUpsertTier 新建（POST）或修改（PATCH {id}）等级。
func (s *Server) handleUpsertTier(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var req struct {
		Name              string `json:"name"`
		MaxDailyAdds      int    `json:"max_daily_adds"`
		MaxDailyDownloads *int   `json:"max_daily_downloads"`
		MinIntervalMin    int    `json:"min_interval_minutes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		errJSON(w, 400, err)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		errJSON(w, 400, errStr("等级名称必填"))
		return
	}
	if req.MaxDailyAdds < 0 || req.MinIntervalMin < 0 {
		errJSON(w, 400, errStr("配额与频率下限不能为负"))
		return
	}
	t := &store.UserTier{Name: req.Name, MaxDailyAdds: req.MaxDailyAdds, MinIntervalMin: req.MinIntervalMin}
	t.MaxDailyDownloads = req.MaxDailyAdds
	if req.MaxDailyDownloads != nil {
		if *req.MaxDailyDownloads < 0 {
			errJSON(w, 400, errStr("每日下载配额不能为负"))
			return
		}
		t.MaxDailyDownloads = *req.MaxDailyDownloads
	}
	if p := r.PathValue("id"); p != "" {
		t.ID, _ = strconv.ParseInt(p, 10, 64)
		if req.MaxDailyDownloads == nil {
			if old, err := s.Deps.St.GetTier(t.ID); err == nil {
				t.MaxDailyDownloads = old.MaxDailyDownloads
			}
		}
	}
	id, err := s.Deps.St.UpsertTier(t)
	if err != nil {
		errJSON(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]any{"id": id})
}

// handleDeleteTier 删除等级（在用时拒绝）。
func (s *Server) handleDeleteTier(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := s.Deps.St.DeleteTier(id); err != nil {
		errJSON(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
