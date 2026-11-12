package store

import (
	"errors"
	"fmt"
	"math"
)

const jobClaimSchema = `CREATE TABLE IF NOT EXISTS job_claims(job_id INTEGER PRIMARY KEY REFERENCES jobs(id) ON DELETE CASCADE,generation INTEGER NOT NULL CHECK(generation>0));`

var ErrJobOwnershipLost = errors.New("job execution no longer owns its durable claim")

// ClaimJob is the only execution entry point. Duplicate/stale queue entries do
// not run handlers, and a restarted execution receives a new generation.
func (s *Store) ClaimJob(id int64) (*Job, int64, bool, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, 0, false, err
	}
	defer tx.Rollback()
	j, err := scanJob(tx.QueryRow(`UPDATE jobs SET state='running',detail='',error='',updated_at=? WHERE id=? AND state='queued' RETURNING `+jobColumns, Now(), id))
	if errors.Is(err, ErrNotFound) {
		return nil, 0, false, nil
	}
	if err != nil {
		return nil, 0, false, err
	}
	var generation int64
	if err = tx.QueryRow(`INSERT INTO job_claims VALUES(?,1) ON CONFLICT(job_id) DO UPDATE SET generation=generation+1 RETURNING generation`, id).Scan(&generation); err != nil {
		return nil, 0, false, err
	}
	if err = tx.Commit(); err != nil {
		return nil, 0, false, err
	}
	return j, generation, true, nil
}
func (s *Store) UpdateClaimedJob(id, generation int64, state, detail, message string, progress float64) error {
	switch state {
	case "running", "queued", "done", "failed":
	default:
		return fmt.Errorf("invalid job execution state %q", state)
	}
	if generation < 1 || math.IsNaN(progress) || math.IsInf(progress, 0) || progress < 0 || progress > 1 {
		return fmt.Errorf("invalid job claim/progress")
	}
	result, err := s.DB.Exec(`UPDATE jobs SET state=?,detail=?,error=?,progress=?,updated_at=? WHERE id=? AND state='running' AND EXISTS(SELECT 1 FROM job_claims c WHERE c.job_id=jobs.id AND c.generation=?)`, state, detail, message, progress, Now(), id, generation)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrJobOwnershipLost
	}
	return nil
}
func (s *Store) RecoverQueuedJobs() ([]QueuedJob, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`UPDATE jobs SET state='queued',updated_at=? WHERE state='running'`, Now()); err != nil {
		return nil, err
	}
	rows, err := queuedJobs(tx)
	if err != nil {
		return nil, err
	}
	return rows, tx.Commit()
}
