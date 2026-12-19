package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"bili-saver/internal/images"
	"bili-saver/internal/nodeauth"
	"bili-saver/internal/sysres"
)

type cleanupManager struct {
	closed bool
	wg     sync.WaitGroup
	mu     sync.Mutex
	job    *cleanupJob
}

type cleanupRequest struct {
	ConfirmArchive bool     `json:"confirm_archive"`
	Action         string   `json:"action"`
	ID             string   `json:"id"`
	Groups         []string `json:"groups"`
	Days           int      `json:"days"`
}

type cleanupTotal struct {
	Rows    int64    `json:"rows"`
	Files   int      `json:"files"`
	Bytes   int64    `json:"bytes"`
	Samples []string `json:"samples,omitempty"`
}

type cleanupStatus struct {
	ID      string                   `json:"id"`
	State   string                   `json:"state"`
	Days    int                      `json:"days"`
	Groups  map[string]*cleanupTotal `json:"groups"`
	Scanned int                      `json:"scanned"`
	Matched cleanupTotal             `json:"matched"`
	Removed cleanupTotal             `json:"removed"`
	Skipped int                      `json:"skipped"`
	Failed  int                      `json:"failed"`
	Expires int64                    `json:"expires"`
	Message string                   `json:"message,omitempty"`
}

type cleanupJob struct {
	archive *archivePlan
	owner   int64
	dataDir string
	cancel  context.CancelFunc
	status  cleanupStatus
	plan    map[string][]cleanupEntry
	dirs    map[string]os.FileInfo
}

// Only retain the basename and comparison metadata. Paths never come from the request.
type cleanupEntry struct {
	name           string
	size, modified int64
}

const cardCache = "derived/.cache"

var cleanupDirs = map[string]string{"faces": images.FaceDir, "uploaders": images.FaceDir, "cache": cardCache, "logs": "logs"}
var oldLog = regexp.MustCompile(`^service-[0-9]{8}(-[0-9]{6})?\.log\.gz$`)
var cardImage = regexp.MustCompile(`^(cmt|avatar)-[1-9][0-9]*\.jpg$`)

func (s *Server) handleCleanup(w http.ResponseWriter, r *http.Request) {
	user := s.currentUser(r)
	if user.Role != "admin" {
		errJSON(w, 403, errStr("仅管理员可清理存储"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == "GET" {
		m := &s.cleanup
		m.mu.Lock()
		defer m.mu.Unlock()
		j := m.job
		if j == nil || j.owner != user.ID {
			state := "idle"
			if j != nil && j.running() {
				state = "busy"
			}
			writeJSON(w, 200, cleanupStatus{State: state})
			return
		}
		writeJSON(w, 200, j.status)
		return
	}
	var req cleanupRequest
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if media != "application/json" || d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
		errJSON(w, 400, errStr("清理请求格式无效"))
		return
	}
	m := &s.cleanup
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.job
	if m.closed {
		errJSON(w, 503, errStr("服务正在关闭"))
		return
	}
	if req.Action == "preview" {
		if j != nil && j.running() {
			errJSON(w, 409, errStr("已有清理任务运行中"))
			return
		}
		if len(req.Groups) == 0 || req.Days < 0 || req.Days > 36500 {
			errJSON(w, 400, errStr("请选择清理项并检查保留天数"))
			return
		}
		groups := map[string]*cleanupTotal{}
		for _, key := range req.Groups {
			if cleanupDirs[key] == "" && !archiveGroups[key] {
				errJSON(w, 400, errStr("未知清理项"))
				return
			}
			groups[key] = &cleanupTotal{}
		}
		ctx, cancel := context.WithCancel(context.Background())
		j = &cleanupJob{owner: user.ID, dataDir: s.Deps.Cfg.View().DataDir, cancel: cancel,
			status: cleanupStatus{ID: nodeauth.Token(), State: "scanning", Groups: groups, Days: req.Days},
			plan:   map[string][]cleanupEntry{}, dirs: map[string]os.FileInfo{}}
		m.job = j
		m.wg.Add(1)
		go func() { defer m.wg.Done(); s.runCleanup(ctx, j, false) }()
	} else {
		if j == nil || j.owner != user.ID || req.ID != j.status.ID {
			errJSON(w, 409, errStr("任务已变更，请重新预览"))
			return
		}
		switch req.Action {
		case "cancel":
			if j.running() {
				j.cancel()
			} else {
				m.job = nil
				writeJSON(w, 200, cleanupStatus{State: "idle"})
				return
			}
		case "delete":
			if j.status.State != "ready" || time.Now().Unix() >= j.status.Expires || j.dataDir != s.Deps.Cfg.View().DataDir {
				errJSON(w, 409, errStr("预览已失效，请重新扫描"))
				return
			}
			if j.archive != nil {
				if !req.ConfirmArchive {
					errJSON(w, 400, errStr("请明确确认删除归档数据"))
					return
				}
				if gate := s.Deps.ArchiveWrites; gate != nil && !gate.TryLock() {
					errJSON(w, 409, errStr("采集或下载正在写入，请稍后重试，预览已保留"))
					return
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			j.cancel = cancel
			j.status.State = "deleting"
			m.wg.Add(1)
			go func() {
				defer m.wg.Done()
				s.runCleanup(ctx, j, true)
			}()
		default:
			errJSON(w, 400, errStr("未知清理操作"))
			return
		}
	}
	writeJSON(w, 200, j.status)
}

func (j *cleanupJob) running() bool {
	return j.status.State == "scanning" || j.status.State == "deleting"
}

func (s *Server) runCleanup(ctx context.Context, j *cleanupJob, remove bool) {
	m := &s.cleanup
	err := s.processCleanup(ctx, j, remove)
	if remove {
		sysres.InvalidateArchiveStorage(j.dataDir)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	st := &j.status
	switch {
	case ctx.Err() != nil:
		st.State = "stopped"
	case err != nil:
		st.State = "error"
		st.Message = "无法核实目录或归档信息，任务已停止。请检查服务日志。"
		if errors.Is(err, errCleanupChanged) {
			st.Message = err.Error()
		}
		slog.Warn("storage cleanup stopped", "error", err)
	case !remove && (st.Matched.Files > 0 || st.Matched.Rows > 0):
		st.State = "ready"
		const ttl = 15 * time.Minute
		st.Expires = time.Now().Add(ttl).Unix()
		id := st.ID
		time.AfterFunc(ttl, func() {
			m.mu.Lock()
			defer m.mu.Unlock()
			if current := m.job; current != nil && current.status.ID == id && current.status.State == "ready" {
				current.plan = nil
				current.archive = nil
				current.status.State = "expired"
			}
		})
	default:
		st.State = "done"
	}
	j.cancel()
	if st.State != "ready" {
		j.plan = nil
		j.archive = nil
	}
	if remove {
		slog.Info("storage cleanup", "admin", j.owner, "state", st.State, "removed", st.Removed.Files, "rows", st.Removed.Rows, "bytes", st.Removed.Bytes, "skipped", st.Skipped, "failed", st.Failed)
	}
}

// Refresh owner membership before deletion so newly archived uploaders are protected.
func (s *Server) cleanupOwners(ctx context.Context) (map[int64]bool, error) {
	rows, err := s.Deps.St.DB.QueryContext(ctx, "SELECT DISTINCT owner_mid FROM videos WHERE owner_mid>0")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	owners := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		owners[id] = true
	}
	return owners, rows.Err()
}

func cleanupGroup(dir, name string, owners map[int64]bool) string {
	switch dir {
	case images.FaceDir:
		id, err := strconv.ParseInt(strings.TrimSuffix(name, ".jpg"), 10, 64)
		if err == nil && id > 0 && name == strconv.FormatInt(id, 10)+".jpg" {
			if owners[id] {
				return "uploaders"
			}
			return "faces"
		}
	case cardCache:
		if cardImage.MatchString(name) {
			return "cache"
		}
	case "logs":
		if oldLog.MatchString(name) {
			return "logs"
		}
	}
	return ""
}

func openCleanupDir(root *os.Root, dir string) (*os.Root, os.FileInfo, error) {
	var info os.FileInfo
	var err error
	path := ""
	for _, part := range strings.Split(dir, "/") {
		path = filepath.Join(path, part)
		info, err = root.Lstat(path)
		if err != nil {
			return nil, nil, err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, nil, errors.New("unsafe cleanup directory")
		}
	}
	child, err := root.OpenRoot(path)
	if err != nil {
		return nil, nil, err
	}
	actual, err := child.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		child.Close()
		return nil, nil, errors.New("cleanup directory changed")
	}
	return child, actual, nil
}

func (s *Server) processCleanup(ctx context.Context, j *cleanupJob, remove bool) error {
	root, err := os.OpenRoot(j.dataDir)
	if err == nil {
		defer root.Close()
		err = s.cleanArchive(ctx, j, root, remove)
	}
	if remove && j.archive != nil && s.Deps.ArchiveWrites != nil {
		s.Deps.ArchiveWrites.Unlock()
	}
	if err != nil {
		return err
	}
	var owners map[int64]bool
	selected := map[string]bool{}
	for key := range j.status.Groups {
		selected[cleanupDirs[key]] = true
	}
	if selected[images.FaceDir] {
		owners, err = s.cleanupOwners(ctx)
		if err != nil {
			return err
		}
	}
	var active os.FileInfo
	if name := s.Deps.Cfg.View().Log.File; name != "" {
		active, err = os.Stat(name)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	cutoff := time.Now().Add(-time.Duration(j.status.Days) * 24 * time.Hour)
	for _, dir := range []string{images.FaceDir, cardCache, "logs"} {
		if !selected[dir] || (remove && len(j.plan[dir]) == 0) {
			continue
		}
		child, info, err := openCleanupDir(root, dir)
		if os.IsNotExist(err) && !remove {
			continue
		}
		if err != nil {
			return err
		}
		defer child.Close()
		if remove {
			if !os.SameFile(info, j.dirs[dir]) {
				return errors.New("cleanup directory replaced")
			}
			for i, item := range j.plan[dir] {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if i%256 == 0 {
					time.Sleep(time.Millisecond)
				}
				fi, err := child.Lstat(item.name)
				key := cleanupGroup(dir, item.name, owners)
				var skipped, failed bool
				switch {
				case err != nil && !os.IsNotExist(err):
					failed = true
				case err != nil || j.status.Groups[key] == nil || !fi.Mode().IsRegular() || fi.Size() != item.size || fi.ModTime().UnixNano() != item.modified || active != nil && os.SameFile(active, fi):
					skipped = true
				default:
					failed = child.Remove(item.name) != nil
				}
				s.cleanup.mu.Lock()
				if skipped {
					j.status.Skipped++
				} else if failed {
					j.status.Failed++
				} else {
					j.status.Removed.Files++
					j.status.Removed.Bytes += item.size
				}
				s.cleanup.mu.Unlock()
			}
			continue
		}
		j.dirs[dir] = info
		f, err := child.Open(".")
		if err != nil {
			return err
		}
		defer f.Close()
		for {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			entries, readErr := f.ReadDir(256)
			for _, entry := range entries {
				name := entry.Name()
				key := cleanupGroup(dir, name, owners)
				group := j.status.Groups[key]
				if group == nil || !entry.Type().IsRegular() {
					continue
				}
				fi, err := entry.Info()
				if os.IsNotExist(err) {
					continue
				}
				if err != nil {
					return err
				}
				if !fi.Mode().IsRegular() || fi.ModTime().After(cutoff) || active != nil && os.SameFile(active, fi) {
					continue
				}
				j.plan[dir] = append(j.plan[dir], cleanupEntry{name, fi.Size(), fi.ModTime().UnixNano()})
				s.cleanup.mu.Lock()
				group.Files++
				group.Bytes += fi.Size()
				if len(group.Samples) < 3 {
					group.Samples = append(group.Samples, dir+"/"+name)
				}
				j.status.Matched.Files++
				j.status.Matched.Bytes += fi.Size()
				s.cleanup.mu.Unlock()
			}
			s.cleanup.mu.Lock()
			j.status.Scanned += len(entries)
			s.cleanup.mu.Unlock()
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				return readErr
			}
			time.Sleep(time.Millisecond)
		}
	}
	return nil
}
