package store

import (
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func TestConcurrentClaimHasOneOwnerAndFencesStaleWrites(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id, err := st.CreateActiveJobPrio("test", "{}", 0)
	if err != nil {
		t.Fatal(err)
	}
	var won atomic.Int32
	var firstGeneration atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, generation, claimed, e := st.ClaimJob(id)
			if e != nil {
				t.Error(e)
				return
			}
			if claimed {
				won.Add(1)
				firstGeneration.Store(generation)
			}
		}()
	}
	wg.Wait()
	if won.Load() != 1 {
		t.Fatal("multiple handler owners", won.Load())
	}
	queued, err := st.RecoverQueuedJobs()
	if err != nil || len(queued) != 1 {
		t.Fatal("crash recovery lost job", queued, err)
	}
	_, next, claimed, err := st.ClaimJob(id)
	if err != nil || !claimed || next <= firstGeneration.Load() {
		t.Fatal("recovery did not fence prior owner", next, err)
	}
	if err = st.UpdateClaimedJob(id, firstGeneration.Load(), "done", "stale", "", 1); !errors.Is(err, ErrJobOwnershipLost) {
		t.Fatal("stale owner overwrote new execution", err)
	}
	if err = st.UpdateClaimedJob(id, next, "done", "current", "", 1); err != nil {
		t.Fatal(err)
	}
	if err = st.UpdateClaimedJob(id, next, "running", "late progress", "", 0.5); !errors.Is(err, ErrJobOwnershipLost) {
		t.Fatal("late progress reopened terminal job", err)
	}
	_, _, claimed, err = st.ClaimJob(id)
	if err != nil || claimed {
		t.Fatal("terminal queue entry was reexecuted")
	}
}
func TestClaimGenerationFailureRollsBackRunningState(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id, _ := st.CreateActiveJobPrio("test", "{}", 0)
	_, err = st.DB.Exec(`CREATE TRIGGER fail_claim BEFORE INSERT ON job_claims BEGIN SELECT RAISE(FAIL,'injected claim failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = st.ClaimJob(id); err == nil {
		t.Fatal("claim error ignored")
	}
	j, _ := st.GetJob(id)
	if j.State != "queued" {
		t.Fatal("job stuck running without owner")
	}
}
