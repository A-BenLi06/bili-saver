package server

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"

	"bili-saver/internal/archivepath"
)

var archiveGroups = map[string]bool{"video": true, "comments": true, "danmaku": true, "raw": true, "checkpoints": true}

func (s *Server) StopCleanup() {
	m := &s.cleanup
	m.mu.Lock()
	m.closed = true
	if j := m.job; j != nil && j.running() {
		j.cancel()
	}
	m.mu.Unlock()
	m.wg.Wait()
}

type archivePlan struct {
	cutoff  time.Time
	files   map[string]archiveFile
	refs    map[string]*archiveRefs
	records map[string]map[string]recordSet
}
type archiveFile struct {
	Group          string
	Size, Modified int64
}
type archiveRefs struct {
	IDs       []int64
	Videos    []string
	Latest    int64
	Protected bool
}
type recordSet struct {
	Count, Last, MaxID int64
}

var objectVideo = regexp.MustCompile(`^media/objects/[a-f0-9]{2}/[a-f0-9]{2}/[a-f0-9]{64}\.mp4$`)
var legacyVideo = regexp.MustCompile(`^media/(BV[a-zA-Z0-9]+)/p([1-9][0-9]*)/(BV[a-zA-Z0-9]+)-p([1-9][0-9]*)\.mp4$`)
var checkpoint = regexp.MustCompile(`^(tmp/downloads/BV[a-zA-Z0-9]+/[0-9]+/[a-f0-9]{64}/v[0-9]+-c[0-9]+-a[0-9]+|media/BV[a-zA-Z0-9]+/p[0-9]+)/(output\.mp4\.merging|(audio|video)\.m4s\.part(\.segs|\.resume\.json)?)$`)
var dmFile = regexp.MustCompile(`^(media/(BV[a-zA-Z0-9]+)/danmaku_raw/[0-9]+-(seg-[0-9]+\.proto|list-full\.xml)|derived/(BV[a-zA-Z0-9]+)/danmaku/[0-9]+/full\.xml)$`)
var rawObject = regexp.MustCompile(`^raw/objects/[a-f0-9]{2}/[a-f0-9]{2}/[a-f0-9]{64}\.json\.gz$`)

func (p *archivePlan) ref(key string) *archiveRefs {
	if p.refs[key] == nil {
		p.refs[key] = &archiveRefs{}
	}
	return p.refs[key]
}

type cleanupReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (p *archivePlan) readIndex(ctx context.Context, db cleanupReader, j *cleanupJob) error {
	for _, group := range []string{"comments", "danmaku"} {
		if j.status.Groups[group] == nil {
			continue
		}
		id := "rpid"
		if group == "danmaku" {
			id = "dmid"
		}
		// Age is evaluated for a whole video, keeping comment trees and danmaku exports together.
		rows, err := db.QueryContext(ctx, "SELECT bvid,count(*),max(max(first_seen_at,last_seen_at,deleted_at)),max("+id+") FROM "+group+" GROUP BY bvid")
		if err != nil {
			return err
		}
		p.records[group] = map[string]recordSet{}
		for rows.Next() {
			var bvid string
			var set recordSet
			if err := rows.Scan(&bvid, &set.Count, &set.Last, &set.MaxID); err != nil {
				rows.Close()
				return err
			}
			p.records[group][bvid] = set
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	for _, q := range []struct{ group, query string }{
		{"video", "SELECT storage_key,id,CASE WHEN NOT EXISTS(SELECT 1 FROM page_sets WHERE bvid=a.bvid) OR EXISTS(SELECT 1 FROM current_pages WHERE bvid=a.bvid AND cid=a.cid) THEN bvid ELSE '' END,max(created_at,verified_at),role FROM archive_assets a ORDER BY id"},
		{"video", "SELECT local_path,0,bvid,0,'video' FROM videos WHERE local_path<>'' ORDER BY bvid"},
		{"raw", "SELECT body_path,id,'',fetched_at,'raw' FROM snapshots ORDER BY id"},
	} {
		if j.status.Groups[q.group] == nil {
			continue
		}
		rows, err := db.QueryContext(ctx, q.query)
		if err != nil {
			return err
		}
		for rows.Next() {
			var name, bvid, role string
			var id, stamp int64
			if err := rows.Scan(&name, &id, &bvid, &stamp, &role); err != nil {
				rows.Close()
				return err
			}
			key, err := archivepath.Key(j.dataDir, name)
			if err != nil {
				rows.Close()
				return err
			}
			ref := p.ref(key)
			if role != q.group {
				ref.Protected = true
			}
			if id != 0 {
				ref.IDs = append(ref.IDs, id)
			}
			if bvid != "" {
				ref.Videos = append(ref.Videos, bvid)
			}
			ref.Latest = max(ref.Latest, stamp)
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) cleanArchive(ctx context.Context, j *cleanupJob, root *os.Root, remove bool) error {
	enabled := false
	for key := range j.status.Groups {
		enabled = enabled || archiveGroups[key]
	}
	if !enabled {
		return nil
	}
	if remove {
		return s.applyArchive(ctx, j, root)
	}
	p := &archivePlan{cutoff: time.Now().Add(-time.Duration(j.status.Days) * 24 * time.Hour), files: map[string]archiveFile{}, refs: map[string]*archiveRefs{}, records: map[string]map[string]recordSet{}}
	if j.archive != nil {
		p.cutoff = j.archive.cutoff
	}
	j.archive = p
	if err := p.readIndex(ctx, s.Deps.St.DB, j); err != nil {
		return err
	}
	selected := j.status.Groups
	trees := []string{}
	if selected["video"] != nil || selected["checkpoints"] != nil || selected["danmaku"] != nil {
		trees = append(trees, "media")
	}
	if selected["checkpoints"] != nil {
		trees = append(trees, "tmp/downloads")
	}
	if selected["raw"] != nil {
		trees = append(trees, "raw")
	}
	if selected["danmaku"] != nil {
		trees = append(trees, "derived")
	}
	freshCheckpoint := map[string]bool{}
	freshDM := map[string]bool{}
	for _, tree := range trees {
		child, _, err := openCleanupDir(root, tree)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		err = fs.WalkDir(child.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			key := path.Join(tree, rel)
			if d.IsDir() {
				if tree == "media" && !strings.Contains(rel, "/") && rel != "." && !strings.HasPrefix(rel, "BV") && !(rel == "objects" && selected["video"] != nil) {
					return fs.SkipDir
				}
				if tree == "derived" && rel != "." && !strings.HasPrefix(rel, "BV") {
					return fs.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			var group, bvid string
			ref := p.refs[key]
			switch {
			case tree == "raw" && (rawObject.MatchString(key) || ref != nil && strings.HasSuffix(key, ".json.gz")):
				group = "raw"
			case objectVideo.MatchString(key):
				group = "video"
			case checkpoint.MatchString(key):
				group = "checkpoints"
			case dmFile.MatchString(key):
				group = "danmaku"
				bvid = strings.Split(key, "/")[1]
			default:
				m := legacyVideo.FindStringSubmatch(key)
				if m == nil || m[1] != m[3] || m[2] != m[4] {
					return nil
				}
				group = "video"
			}
			if selected[group] == nil {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			s.cleanup.mu.Lock()
			j.status.Scanned++
			s.cleanup.mu.Unlock()
			if info.ModTime().After(p.cutoff) || ref != nil && (ref.Protected || ref.Latest > p.cutoff.Unix()) {
				if group == "checkpoints" {
					freshCheckpoint[path.Dir(key)] = true
				}
				if group == "danmaku" {
					freshDM[bvid] = true
				}
				return nil
			}
			p.files[key] = archiveFile{group, info.Size(), info.ModTime().UnixNano()}
			return nil
		})
		child.Close()
		if err != nil {
			return err
		}
	}
	for group, sets := range p.records {
		for bvid, set := range sets {
			if set.Last > p.cutoff.Unix() || group == "danmaku" && freshDM[bvid] {
				if group == "danmaku" {
					freshDM[bvid] = true
				}
				delete(sets, bvid)
				continue
			}
			s.matchArchive(j, group, bvid, 0, 0, set.Count)
		}
	}
	for key, f := range p.files {
		if f.Group == "checkpoints" && freshCheckpoint[path.Dir(key)] || f.Group == "danmaku" && freshDM[strings.Split(key, "/")[1]] {
			delete(p.files, key)
			continue
		}
		var rows int64
		if ref := p.refs[key]; ref != nil {
			rows = int64(len(ref.IDs))
		}
		s.matchArchive(j, f.Group, key, 1, f.Size, rows)
	}
	return nil
}

func (s *Server) matchArchive(j *cleanupJob, key, sample string, files int, size, rows int64) {
	s.cleanup.mu.Lock()
	defer s.cleanup.mu.Unlock()
	g := j.status.Groups[key]
	for _, t := range []*cleanupTotal{g, &j.status.Matched} {
		t.Files += files
		t.Bytes += size
		t.Rows += rows
	}
	if len(g.Samples) < 3 {
		g.Samples = append(g.Samples, sample)
	}
	if files == 0 {
		j.status.Scanned += int(rows)
	}
}

// Rebuild the candidate set under the application writer gate. An older
// preview must never authorize a newly discovered record or file.
func (s *Server) applyArchive(ctx context.Context, j *cleanupJob, root *os.Root) error {
	p := j.archive
	check := &cleanupJob{archive: p, dataDir: j.dataDir, status: cleanupStatus{Days: j.status.Days, Groups: map[string]*cleanupTotal{}}}
	for k := range j.status.Groups {
		check.status.Groups[k] = &cleanupTotal{}
	}
	if err := s.cleanArchive(ctx, check, root, false); err != nil {
		return err
	}
	q := check.archive
	if !reflect.DeepEqual(p.files, q.files) || !reflect.DeepEqual(p.records, q.records) {
		return errCleanupChanged
	}
	for key := range p.files {
		if !reflect.DeepEqual(p.refs[key], q.refs[key]) {
			return errCleanupChanged
		}
	}
	// Commit record removals together. Process indexed files in bounded
	// batches so cancellation never detaches the remainder of a large archive.
	records := &archivePlan{records: p.records, files: map[string]archiveFile{}, refs: p.refs}
	var count int64
	for _, sets := range p.records {
		for _, set := range sets {
			count += set.Count
		}
	}

	keys := make([]string, 0, len(p.files))
	for key := range p.files {
		keys = append(keys, key)
	}
	// Keep each download directory together. Remove resume identity before
	// partial streams so interrupted removal cannot reuse stale segment state.
	sort.Slice(keys, func(i, k int) bool {
		a, b := keys[i], keys[k]
		if path.Dir(a) == path.Dir(b) {
			if strings.HasSuffix(a, ".resume.json") != strings.HasSuffix(b, ".resume.json") {
				return strings.HasSuffix(a, ".resume.json")
			}
			return a > b
		}
		return path.Dir(a) < path.Dir(b)
	})
	for len(keys) > 0 || len(records.records) > 0 {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n := min(256, len(keys))
		for n < len(keys) && p.files[keys[n-1]].Group == "checkpoints" && path.Dir(keys[n-1]) == path.Dir(keys[n]) {
			n++
		}
		batch := records
		for _, key := range keys[:n] {
			batch.files[key] = p.files[key]
			if ref := p.refs[key]; ref != nil {
				count += int64(len(ref.IDs))
			}
		}
		if err := s.commitCleanup(ctx, j, batch, count); err != nil {
			return err
		}
		for _, key := range keys[:n] {
			f := p.files[key]
			child, _, e := openCleanupDir(root, path.Dir(key))
			skipped := false
			if e == nil {
				name := path.Base(key)
				var info os.FileInfo
				info, e = child.Lstat(name)
				if e == nil {
					if !info.Mode().IsRegular() || info.Size() != f.Size || info.ModTime().UnixNano() != f.Modified {
						skipped = true
					} else {
						e = child.Remove(name)
					}
				}
				child.Close()
			}
			s.cleanup.mu.Lock()
			if skipped || os.IsNotExist(e) {
				j.status.Skipped++
			} else if e != nil {
				j.status.Failed++
			} else {
				j.status.Removed.Files++
				j.status.Removed.Bytes += f.Size
			}
			s.cleanup.mu.Unlock()
		}
		keys = keys[n:]
		records = &archivePlan{files: map[string]archiveFile{}, refs: p.refs}
		count = 0
	}
	return nil
}

func (s *Server) commitCleanup(ctx context.Context, j *cleanupJob, p *archivePlan, count int64) error {
	tx, err := s.Deps.St.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := p.pruneIndex(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.cleanup.mu.Lock()
	j.status.Removed.Rows += count
	s.cleanup.mu.Unlock()
	return nil
}

var errCleanupChanged = errors.New("归档内容已变化，请重新预览后再清理")

func (p *archivePlan) pruneIndex(ctx context.Context, tx *sql.Tx) error {
	exec := func(query string, args ...any) error { _, err := tx.ExecContext(ctx, query, args...); return err }
	for group, sets := range p.records {
		for bvid, set := range sets {
			var queries []string
			if group == "comments" {
				queries = []string{
					"DELETE FROM comments_fts WHERE rowid IN (SELECT rpid FROM comments WHERE bvid=?)",
					"DELETE FROM comment_scan_seen WHERE bvid=?", "DELETE FROM comment_scan_roots WHERE bvid=?",
					"DELETE FROM comment_scan_state WHERE bvid=?", "DELETE FROM comment_sync_state WHERE bvid=?",
					"UPDATE videos SET last_comments_at=0,comments_anomaly=0 WHERE bvid=?",
				}
			} else {
				queries = []string{"DELETE FROM danmaku_sync_state WHERE bvid=?", "UPDATE videos SET last_danmaku_at=0,danmaku_anomaly=0 WHERE bvid=?"}
			}
			for _, query := range queries {
				if err := exec(query, bvid); err != nil {
					return err
				}
			}
			if err := exec("DELETE FROM collection_status WHERE bvid=? AND component=?", bvid, group); err != nil {
				return err
			}
			result, err := tx.ExecContext(ctx, "DELETE FROM "+group+" WHERE bvid=?", bvid)
			if err != nil {
				return err
			}
			if n, err := result.RowsAffected(); err != nil || n != set.Count {
				return errCleanupChanged
			}
		}
	}
	videos := map[string]bool{}
	var snapshots, assets []int64
	for key, f := range p.files {
		if f.Group == "video" {
			if m := legacyVideo.FindStringSubmatch(key); m != nil {
				videos[m[1]] = true
			}
		}
		ref := p.refs[key]
		if ref == nil {
			continue
		}
		switch f.Group {
		case "video":
			assets = append(assets, ref.IDs...)
			for _, id := range ref.Videos {
				videos[id] = true
			}
		case "raw":
			snapshots = append(snapshots, ref.IDs...)
		}
	}
	for bvid := range videos {
		if err := exec("UPDATE videos SET downloaded=0,local_path='' WHERE bvid=?", bvid); err != nil {
			return err
		}
	}
	if len(assets) > 0 || len(snapshots) > 0 {
		if err := exec("CREATE TEMP TABLE cleanup_ids(id INTEGER PRIMARY KEY)"); err != nil {
			return err
		}
		for _, batch := range []struct {
			ids     []int64
			queries []string
		}{
			{assets, []string{"DELETE FROM archive_assets WHERE id IN (SELECT id FROM cleanup_ids)"}},
			{snapshots, []string{"DELETE FROM collection_run_snapshots WHERE snapshot_id IN (SELECT id FROM cleanup_ids)", "DELETE FROM snapshots WHERE id IN (SELECT id FROM cleanup_ids)"}},
		} {
			if len(batch.ids) == 0 {
				continue
			}
			if err := exec("DELETE FROM cleanup_ids"); err != nil {
				return err
			}
			for len(batch.ids) > 0 {
				n := min(500, len(batch.ids))
				args := make([]any, n)
				for i, v := range batch.ids[:n] {
					args[i] = v
				}
				if err := exec("INSERT INTO cleanup_ids(id) VALUES "+strings.TrimSuffix(strings.Repeat("(?),", n), ","), args...); err != nil {
					return err
				}
				batch.ids = batch.ids[n:]
			}
			for _, query := range batch.queries {
				if err := exec(query); err != nil {
					return err
				}
			}
		}
		if err := exec("DROP TABLE temp.cleanup_ids"); err != nil {
			return err
		}
	}
	return nil
}
