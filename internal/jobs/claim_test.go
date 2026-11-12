package jobs

import (
	"bili-saver/internal/store"
	"context"
	"sync/atomic"
	"testing"
)

func TestStaleReadyEntryDoesNotReexecuteHandler(t *testing.T) {
	st := executionStore(t)
	m := NewManager(st, nil, 1)
	var calls atomic.Int32
	m.Register("test", func(context.Context, *store.Job, ProgressFn) error { calls.Add(1); return nil })
	id, err := m.Submit("test", nil)
	if err != nil {
		t.Fatal(err)
	}
	m.process(t.Context(), id)
	m.process(t.Context(), id)
	if calls.Load() != 1 {
		t.Fatal("duplicate ready entry executed", calls.Load())
	}
	job, _ := st.GetJob(id)
	if job.State != "done" {
		t.Fatal(job.State)
	}
}
