package collector

import (
	"bili-saver/internal/store"
	"context"
	"errors"
	"fmt"
	"strings"
)

type collectionAttempt struct {
	collector *Collector
	run       *store.CollectionRun
	result    *Result
	fresh     store.CollectionFreshness
	events    []store.ArchiveEvent
}

func (a *collectionAttempt) begin(ctx context.Context, cid int64, name string) (context.Context, error) {
	if err := a.collector.St.BeginCollectionComponent(a.run.ID, cid, name, a.run.Epoch); err != nil {
		return ctx, err
	}
	return store.WithCollectionComponent(ctx, a.run.ID, cid, name), nil
}
func (a *collectionAttempt) finish(cid int64, name string, epoch int64, state string, seen int, eligible bool, cause error) error {
	return a.collector.St.FinishCollectionComponent(a.run.ID, cid, name, epoch, state, seen, eligible, cause)
}
func (a *collectionAttempt) complete(cause error) error {
	state := "complete"
	if a.result.Gone {
		state = "gone"
	} else if len(a.result.Warnings) > 0 {
		state = "partial"
	}
	if cause != nil {
		state = "failed"
		if errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
			state = "cancelled"
		}
	}
	message := cause
	if message == nil && len(a.result.Warnings) > 0 {
		message = fmt.Errorf("%s", strings.Join(a.result.Warnings, "; "))
	}
	events := a.events
	if cause != nil {
		events = nil
	}
	if err := a.collector.St.FinishCollectionRun(a.run.ID, state, message, a.fresh, events); err != nil {
		return err
	}
	for _, event := range events {
		a.collector.Emitter.Emit(event.Name, event.Payload)
	}
	return nil
}
