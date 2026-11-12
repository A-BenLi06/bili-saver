package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

const collectionRunSchema = `
CREATE TABLE IF NOT EXISTS collection_runs(id INTEGER PRIMARY KEY AUTOINCREMENT,bvid TEXT NOT NULL,epoch INTEGER NOT NULL,options TEXT NOT NULL,state TEXT NOT NULL CHECK(state IN('running','complete','partial','failed','cancelled','interrupted','gone')),started_at INTEGER NOT NULL,finished_at INTEGER NOT NULL DEFAULT 0,error TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS idx_collection_runs_video ON collection_runs(bvid,id DESC);
CREATE TABLE IF NOT EXISTS collection_components(run_id INTEGER NOT NULL,cid INTEGER NOT NULL,component TEXT NOT NULL,epoch INTEGER NOT NULL,state TEXT NOT NULL,started_at INTEGER NOT NULL,finished_at INTEGER NOT NULL DEFAULT 0,structured_at INTEGER NOT NULL DEFAULT 0,eligible INTEGER NOT NULL DEFAULT 0,acknowledged INTEGER NOT NULL DEFAULT 0,seen INTEGER NOT NULL DEFAULT 0,deleted INTEGER NOT NULL DEFAULT 0,error TEXT NOT NULL DEFAULT '',PRIMARY KEY(run_id,cid,component));
CREATE TABLE IF NOT EXISTS collection_run_snapshots(run_id INTEGER NOT NULL,cid INTEGER NOT NULL,component TEXT NOT NULL,snapshot_id INTEGER NOT NULL,PRIMARY KEY(run_id,snapshot_id),FOREIGN KEY(run_id,cid,component) REFERENCES collection_components(run_id,cid,component),FOREIGN KEY(snapshot_id) REFERENCES snapshots(id));
CREATE INDEX IF NOT EXISTS idx_collection_raw_component ON collection_run_snapshots(run_id,cid,component);
`

type CollectionRun struct {
	ID         int64                 `json:"id"`
	Bvid       string                `json:"bvid"`
	Epoch      int64                 `json:"epoch"`
	Options    string                `json:"options"`
	State      string                `json:"state"`
	StartedAt  int64                 `json:"started_at"`
	FinishedAt int64                 `json:"finished_at"`
	Error      string                `json:"error,omitempty"`
	Components []CollectionComponent `json:"components"`
}
type CollectionComponent struct {
	Cid          int64  `json:"cid"`
	Component    string `json:"component"`
	Epoch        int64  `json:"epoch"`
	State        string `json:"state"`
	StartedAt    int64  `json:"started_at"`
	FinishedAt   int64  `json:"finished_at"`
	StructuredAt int64  `json:"structured_at"`
	Eligible     bool   `json:"reconciliation_eligible"`
	Acknowledged bool   `json:"reconciliation_acknowledged"`
	Seen         int    `json:"seen"`
	Deleted      int64  `json:"deleted"`
	Error        string `json:"error,omitempty"`
	Snapshots    int    `json:"raw_snapshots"`
}
type collectionContext struct {
	RunID, Cid int64
	Component  string
}
type collectionKey struct{}

func WithCollectionComponent(ctx context.Context, runID, cid int64, component string) context.Context {
	return context.WithValue(ctx, collectionKey{}, collectionContext{runID, cid, component})
}
func (s *Store) BeginCollectionRun(bvid string, minimumEpoch int64, options any) (*CollectionRun, error) {
	body, err := json.Marshal(options)
	if err != nil {
		return nil, err
	}
	r := &CollectionRun{Bvid: bvid, Options: string(body), State: "running", StartedAt: Now()}
	err = s.DB.QueryRow(`INSERT INTO collection_runs(bvid,epoch,options,state,started_at) SELECT ?,MAX(?,COALESCE(MAX(epoch),0)+1),?,'running',? FROM collection_runs WHERE bvid=? RETURNING id,epoch`, bvid, minimumEpoch, r.Options, r.StartedAt, bvid).Scan(&r.ID, &r.Epoch)
	return r, err
}
func (s *Store) BeginCollectionComponent(runID, cid int64, name string, epoch int64) error {
	res, err := s.DB.Exec(`INSERT INTO collection_components(run_id,cid,component,epoch,state,started_at) SELECT ?,?,?,?,'running',? WHERE EXISTS(SELECT 1 FROM collection_runs WHERE id=? AND state='running' AND epoch=?)`, runID, cid, name, epoch, Now(), runID, epoch)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n != 1 {
		return fmt.Errorf("collection run is not running at the requested epoch")
	}
	return err
}
func (s *Store) FinishCollectionComponent(runID, cid int64, name string, epoch int64, state string, seen int, eligible bool, cause error) error {
	switch state {
	case "complete", "incremental", "partial", "failed", "skipped", "unavailable":
	default:
		return fmt.Errorf("invalid component completion state %q", state)
	}
	message := ""
	if cause != nil {
		state = "failed"
		message = cause.Error()
		eligible = false
	}
	if state == "incremental" && name != "comments" {
		return fmt.Errorf("incremental coverage is only defined for comments")
	}
	if name == "danmaku" && state == "complete" && !eligible {
		return fmt.Errorf("complete danmaku must carry authoritative coverage")
	}
	if eligible && state != "complete" {
		return fmt.Errorf("incomplete component cannot authorize reconciliation")
	}
	structured := int64(0)
	if state == "complete" || state == "incremental" || state == "partial" {
		structured = Now()
	}
	res, err := s.DB.Exec(`UPDATE collection_components SET epoch=?,state=?,finished_at=?,structured_at=?,eligible=?,seen=?,error=? WHERE run_id=? AND cid=? AND component=? AND state='running'`, epoch, state, Now(), structured, eligible, seen, message, runID, cid, name)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n != 1 {
		return fmt.Errorf("collection component is not running")
	}
	return err
}

type CollectionFreshness struct{ Comments, Danmaku, Subtitles bool }
type ArchiveEvent struct {
	Name    string
	Payload map[string]any
}

func (s *Store) FinishCollectionRun(id int64, state string, cause error, fresh CollectionFreshness, events []ArchiveEvent) error {
	switch state {
	case "complete", "partial", "failed", "cancelled", "interrupted", "gone":
	default:
		return fmt.Errorf("invalid collection completion state %q", state)
	}
	if state == "complete" && cause != nil {
		return fmt.Errorf("a failed collection cannot be complete: %w", cause)
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var bvid string
	var epoch int64
	if err = tx.QueryRow(`SELECT bvid,epoch FROM collection_runs WHERE id=? AND state='running'`, id).Scan(&bvid, &epoch); err != nil {
		return err
	}
	message := ""
	if cause != nil {
		message = cause.Error()
	}
	if state == "complete" {
		var incomplete bool
		if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM collection_components WHERE run_id=? AND state NOT IN('complete','incremental','skipped','unavailable'))`, id).Scan(&incomplete); err != nil {
			return err
		}
		if incomplete {
			return fmt.Errorf("collection has unfinished or failed components")
		}
	}
	componentState, componentMessage := state, message
	if state == "partial" {
		componentState = "failed"
		if componentMessage == "" {
			componentMessage = "component did not finish"
		}
	} else if state == "gone" {
		componentState = "unavailable"
	}
	if _, err = tx.Exec(`UPDATE collection_components SET state=?,finished_at=?,error=? WHERE run_id=? AND state='running'`, componentState, Now(), componentMessage, id); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE collection_runs SET state=?,finished_at=?,error=? WHERE id=?`, state, Now(), message, id); err != nil {
		return err
	}
	// Freshness is derived from the persisted component outcomes, never caller booleans alone.
	for _, item := range []struct {
		name, column string
		requested    bool
	}{{"comments", "last_comments_at", fresh.Comments}, {"danmaku", "last_danmaku_at", fresh.Danmaku}, {"subtitles", "last_subtitles_at", fresh.Subtitles}} {
		if !item.requested {
			continue
		}
		var good bool
		err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM collection_components WHERE run_id=? AND component=?) AND NOT EXISTS(SELECT 1 FROM collection_components WHERE run_id=? AND component=? AND (state NOT IN('complete','incremental') OR structured_at=0 OR (eligible=1 AND acknowledged=0)))`, id, item.name, id, item.name).Scan(&good)
		if err != nil {
			return err
		}
		if !good {
			if cause != nil {
				continue
			}
			return fmt.Errorf("cannot advance %s freshness from incomplete evidence", item.name)
		}
		if _, err = tx.Exec(`UPDATE videos SET `+item.column+`=MAX(`+item.column+`,?) WHERE bvid=?`, epoch, bvid); err != nil {
			return err
		}
	}
	for _, event := range events {
		if _, err = enqueueEvent(tx, event.Name, event.Payload); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func verifyCollectionCoverage(tx *sql.Tx, runID int64, bvid string, cid int64, name string, epoch int64) error {
	var eligible bool
	err := tx.QueryRow(`SELECT c.state='complete' AND c.eligible=1 AND r.state='running' FROM collection_components c JOIN collection_runs r ON r.id=c.run_id WHERE c.run_id=? AND c.cid=? AND c.component=? AND c.epoch=? AND r.bvid=?`, runID, cid, name, epoch, bvid).Scan(&eligible)
	if err != nil {
		return err
	}
	if !eligible {
		return fmt.Errorf("collection coverage does not authorize reconciliation")
	}
	return nil
}
func acknowledgeCollection(tx *sql.Tx, runID, cid int64, name string, deleted int64) error {
	_, err := tx.Exec(`UPDATE collection_components SET acknowledged=1,deleted=deleted+? WHERE run_id=? AND cid=? AND component=?`, deleted, runID, cid, name)
	return err
}
func (s *Store) AddCollectionSnapshot(ctx context.Context, sp *Snapshot) error {
	ref, ok := ctx.Value(collectionKey{}).(collectionContext)
	if !ok {
		return s.AddSnapshot(sp)
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var snapshotID int64
	if err = tx.QueryRow(`INSERT INTO snapshots(endpoint,params_json,resp_hash,body_path,status_code,fetched_at) VALUES(?,?,?,?,?,?) RETURNING id`, sp.Endpoint, sp.ParamsJSON, sp.RespHash, sp.BodyPath, sp.StatusCode, sp.FetchedAt).Scan(&snapshotID); err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO collection_run_snapshots VALUES(?,?,?,?)`, ref.RunID, ref.Cid, ref.Component, snapshotID); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) RecoverCollectionRuns() error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`UPDATE collection_components SET state='interrupted',finished_at=?,error='process stopped before component acknowledgement' WHERE state='running' AND run_id IN(SELECT id FROM collection_runs WHERE state='running')`, Now()); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE collection_runs SET state='interrupted',finished_at=?,error='process stopped before round completion' WHERE state='running'`, Now()); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) CollectionRuns(bvid string, limit int) ([]CollectionRun, error) {
	limit = max(1, min(limit, 100))
	rows, err := s.DB.Query(`SELECT id,bvid,epoch,options,state,started_at,finished_at,error FROM collection_runs WHERE bvid=? ORDER BY id DESC LIMIT ?`, bvid, limit)
	if err != nil {
		return nil, err
	}
	out := []CollectionRun{}
	for rows.Next() {
		var r CollectionRun
		if err = rows.Scan(&r.ID, &r.Bvid, &r.Epoch, &r.Options, &r.State, &r.StartedAt, &r.FinishedAt, &r.Error); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range out {
		r := &out[i]
		rows, err = s.DB.Query(`SELECT c.cid,c.component,c.epoch,c.state,c.started_at,c.finished_at,c.structured_at,c.eligible,c.acknowledged,c.seen,c.deleted,c.error,(SELECT COUNT(*) FROM collection_run_snapshots raw WHERE raw.run_id=c.run_id AND raw.cid=c.cid AND raw.component=c.component) FROM collection_components c WHERE c.run_id=? ORDER BY c.component,c.cid`, r.ID)
		if err != nil {
			return nil, err
		}
		r.Components = []CollectionComponent{}
		for rows.Next() {
			var c CollectionComponent
			if err = rows.Scan(&c.Cid, &c.Component, &c.Epoch, &c.State, &c.StartedAt, &c.FinishedAt, &c.StructuredAt, &c.Eligible, &c.Acknowledged, &c.Seen, &c.Deleted, &c.Error, &c.Snapshots); err != nil {
				rows.Close()
				return nil, err
			}
			r.Components = append(r.Components, c)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
