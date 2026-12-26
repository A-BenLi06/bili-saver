package archiveops

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"bili-saver/internal/archiveguard"
	"bili-saver/internal/archivepath"
	"bili-saver/internal/assets"
	"bili-saver/internal/store"
)

type Issue struct {
	Kind    string `json:"kind"`
	Key     string `json:"key,omitempty"`
	Message string `json:"message"`
}
type DisappearanceReview struct {
	Bvid  string `json:"bvid"`
	Cid   int64  `json:"cid"`
	Epoch int64  `json:"epoch"`
	Count int    `json:"count"`
}
type Report struct {
	DisappearanceReview []DisappearanceReview `json:"disappearance_review,omitempty"`
	Schema              int                   `json:"schema"`
	DatabaseOK          bool                  `json:"database_ok"`
	FilesChecked        int                   `json:"files_checked"`
	Issues              []Issue               `json:"issues"`
}

func Check(ctx context.Context, root string) (*Report, error) {
	if _, err := os.Stat(filepath.Join(root, "bili-saver.db")); err != nil {
		return nil, err
	}
	lock, err := archiveguard.Acquire(root)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	return checkLocked(ctx, root)
}

func checkLocked(ctx context.Context, root string) (*Report, error) {
	db, err := openReadOnly(ctx, root)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	r := &Report{Issues: []Issue{}}
	if r.Schema, err = readArchiveSchema(ctx, db); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `PRAGMA quick_check`)
	if err != nil {
		return nil, err
	}
	r.DatabaseOK = true
	for rows.Next() {
		var message string
		if err = rows.Scan(&message); err != nil {
			rows.Close()
			return nil, err
		}
		if message != "ok" {
			r.DatabaseOK = false
			r.Issues = append(r.Issues, Issue{Kind: "database", Message: message})
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if r.Schema > store.SchemaVersion {
		r.Issues = append(r.Issues, Issue{Kind: "schema", Message: "database requires a newer application"})
		return r, nil
	}
	rows, err = db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var table, parent string
		var row sql.NullInt64
		var constraint int
		if err = rows.Scan(&table, &row, &parent, &constraint); err != nil {
			rows.Close()
			return nil, err
		}
		r.DatabaseOK = false
		r.Issues = append(r.Issues, Issue{"database", table, fmt.Sprintf("foreign key %d references missing %s row (rowid %v)", constraint, parent, row)})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if hasTable(db, "page_sets") && hasTable(db, "archive_assets") {
		rows, err = db.QueryContext(ctx, `SELECT bvid FROM videos WHERE downloaded=1`)
		if err != nil {
			return nil, err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return nil, err
		}
		st := &store.Store{DB: db}
		for _, id := range ids {
			if err = ctx.Err(); err != nil {
				return nil, err
			}
			pages, e := st.ListPages(id)
			if e != nil {
				r.Issues = append(r.Issues, Issue{"parts", id, e.Error()})
				continue
			}
			for _, part := range pages {
				// Indexed files are already verified by digest in the asset pass below.
				if _, err := st.FindAsset(id, part.Cid, "video", ""); err == nil {
					continue
				} else if err != store.ErrNotFound {
					return nil, err
				}
				key, e := st.PartLocalPath(id, part.Page)
				if e == nil {
					var path string
					path, e = archivepath.Resolve(root, key)
					if e == nil {
						var info os.FileInfo
						info, e = os.Stat(path)
						if e == nil && (!info.Mode().IsRegular() || info.Size() == 0) {
							e = fmt.Errorf("empty or invalid video")
						}
					}
				}
				if e != nil {
					r.Issues = append(r.Issues, Issue{"parts", id, fmt.Sprintf("P%d CID %d: %v", part.Page, part.Cid, e)})
				}
			}
		}
	}
	for _, item := range []struct{ table, column string }{{"videos", "local_path"}, {"subtitles", "file_path"}} {
		rows, err = db.QueryContext(ctx, `SELECT DISTINCT `+item.column+` FROM `+item.table+` WHERE `+item.column+`<>''`)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var key string
			if err = rows.Scan(&key); err != nil {
				rows.Close()
				return nil, err
			}
			p, e := archivepath.Resolve(root, key)
			if e == nil {
				var fi os.FileInfo
				fi, e = os.Stat(p)
				if e == nil && (!fi.Mode().IsRegular() || fi.Size() == 0) {
					e = fmt.Errorf("not a nonempty regular file")
				}
			}
			if e != nil {
				r.Issues = append(r.Issues, Issue{item.table, key, e.Error()})
			}
			r.FilesChecked++
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	rows, err = db.QueryContext(ctx, `SELECT DISTINCT body_path,resp_hash FROM snapshots`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var key, want string
		if err = rows.Scan(&key, &want); err != nil {
			rows.Close()
			return nil, err
		}
		e := verifySnapshot(ctx, root, key, want)
		if e != nil {
			r.Issues = append(r.Issues, Issue{"snapshot", key, e.Error()})
		}
		r.FilesChecked++
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	var indexed bool
	if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='archive_assets')`).Scan(&indexed); err != nil {
		return nil, err
	}
	if indexed {
		st := &store.Store{DB: db}
		entries, e := st.Assets("")
		if e != nil {
			return nil, e
		}
		service := assets.Service{Store: st, Root: root}
		for _, a := range entries {
			if err = ctx.Err(); err != nil {
				return nil, err
			}
			if e = service.Verify(ctx, &a); e != nil {
				r.Issues = append(r.Issues, Issue{"asset", a.StorageKey, e.Error()})
			}
			r.FilesChecked++
		}
	}
	partQuery := `SELECT bvid,page,COUNT(*) FROM pages GROUP BY bvid,page HAVING COUNT(*)>1`
	if hasTable(db, "current_pages") {
		partQuery += ` AND NOT EXISTS(SELECT 1 FROM current_pages cp WHERE cp.bvid=pages.bvid AND cp.page=pages.page)`
	}
	rows, err = db.QueryContext(ctx, partQuery)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var bvid string
		var page, count int
		if err = rows.Scan(&bvid, &page, &count); err != nil {
			rows.Close()
			return nil, err
		}
		r.Issues = append(r.Issues, Issue{"historical-parts", bvid, fmt.Sprintf("part %d has %d retained CID versions; current-page projection and asset provenance must be checked", page, count)})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = db.QueryContext(ctx, `SELECT bvid,cid,deleted_at,COUNT(*) FROM danmaku WHERE status='deleted' GROUP BY bvid,cid,deleted_at HAVING COUNT(*)>100 ORDER BY bvid,cid,deleted_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var candidate DisappearanceReview
		if err = rows.Scan(&candidate.Bvid, &candidate.Cid, &candidate.Epoch, &candidate.Count); err != nil {
			return nil, err
		}
		r.DisappearanceReview = append(r.DisappearanceReview, candidate)
	}
	return r, rows.Err()
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}
func verifySnapshot(ctx context.Context, root, key, want string) error {
	p, err := archivepath.Resolve(root, key)
	if err != nil {
		return err
	}
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	h := sha256.New()
	if _, err = io.Copy(h, contextReader{ctx, gz}); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		return fmt.Errorf("raw response checksum mismatch")
	}
	return nil
}

func hasTable(db *sql.DB, name string) bool {
	var yes bool
	_ = db.QueryRow(`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name=?)`, name).Scan(&yes)
	return yes
}
