package store

import (
	"errors"
	"path/filepath"
	"testing"
)

func collectionFixture(t *testing.T) (*Store, *CollectionRun) {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err = st.UpsertVideo(&Video{Bvid: "BVrun", FirstArchivedAt: 1, LastDanmakuAt: 1}); err != nil {
		t.Fatal(err)
	}
	r, err := st.BeginCollectionRun("BVrun", 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	return st, r
}
func TestPartialRunCannotAuthorizeReconciliationOrFreshness(t *testing.T) {
	st, r := collectionFixture(t)
	if err := st.BeginCollectionComponent(r.ID, 2, "danmaku", r.Epoch); err != nil {
		t.Fatal(err)
	}
	if err := st.FinishCollectionComponent(r.ID, 2, "danmaku", r.Epoch, "partial", 0, false, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.ReconcileDanmaku("BVrun", 2, r.Epoch, false, 0, r.ID); err == nil {
		t.Fatal("partial collection authorized reconciliation")
	}
	if err := st.FinishCollectionRun(r.ID, "partial", nil, CollectionFreshness{Danmaku: true}, nil); err == nil {
		t.Fatal("partial evidence advanced freshness")
	}
	v, _ := st.GetVideo("BVrun")
	if v.LastDanmakuAt != 1 {
		t.Fatal("incomplete refresh was published")
	}
	if err := st.FinishCollectionRun(r.ID, "failed", errors.New("incomplete"), CollectionFreshness{Danmaku: true}, nil); err != nil {
		t.Fatal(err)
	}
	runs, _ := st.CollectionRuns("BVrun", 10)
	if runs[0].State != "failed" {
		t.Fatal("failure not auditable")
	}
}
func TestReconciliationAndRunAcknowledgementRollBackTogether(t *testing.T) {
	st, r := collectionFixture(t)
	if err := st.UpsertDanmakuBatch([]*Danmaku{{Dmid: 1, Bvid: "BVrun", Cid: 2, FirstSeenAt: 1, LastSeenAt: 1}}); err != nil {
		t.Fatal(err)
	}
	_ = st.BeginCollectionComponent(r.ID, 2, "danmaku", r.Epoch)
	if err := st.FinishCollectionComponent(r.ID, 2, "danmaku", r.Epoch, "complete", 0, true, nil); err != nil {
		t.Fatal(err)
	}
	_, err := st.DB.Exec(`CREATE TRIGGER fail_ack BEFORE UPDATE ON collection_components WHEN new.acknowledged=1 BEGIN SELECT RAISE(FAIL,'injected acknowledgement failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = st.ReconcileDanmaku("BVrun", 2, r.Epoch, false, 0, r.ID); err == nil {
		t.Fatal("acknowledgement failure hidden")
	}
	var status string
	if err = st.DB.QueryRow(`SELECT status FROM danmaku WHERE dmid=1`).Scan(&status); err != nil || status != "visible" {
		t.Fatal("origin mark survived failed acknowledgement", status, err)
	}
	_, _ = st.DB.Exec(`DROP TRIGGER fail_ack`)
	n, _, err := st.ReconcileDanmaku("BVrun", 2, r.Epoch, false, 0, r.ID)
	if err != nil || n != 1 {
		t.Fatal("replay failed", n, err)
	}
	if err = st.FinishCollectionRun(r.ID, "complete", nil, CollectionFreshness{Danmaku: true}, nil); err != nil {
		t.Fatal(err)
	}
	runs, _ := st.CollectionRuns("BVrun", 10)
	if !runs[0].Components[0].Acknowledged || runs[0].Components[0].Deleted != 1 {
		t.Fatal("decision audit missing")
	}
}
func TestRoundCompletionFreshnessAndEventsAreAtomic(t *testing.T) {
	st, r := collectionFixture(t)
	_ = st.BeginCollectionComponent(r.ID, 2, "subtitles", r.Epoch)
	_ = st.FinishCollectionComponent(r.ID, 2, "subtitles", r.Epoch, "complete", 0, false, nil)
	_, err := st.DB.Exec(`CREATE TRIGGER fail_event BEFORE INSERT ON archive_events BEGIN SELECT RAISE(FAIL,'injected outbox failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	events := []ArchiveEvent{{Name: "video.archived", Payload: map[string]any{"bvid": "BVrun"}}}
	if err = st.FinishCollectionRun(r.ID, "complete", nil, CollectionFreshness{Subtitles: true}, events); err == nil {
		t.Fatal("outbox failure hidden")
	}
	v, _ := st.GetVideo("BVrun")
	runs, _ := st.CollectionRuns("BVrun", 10)
	if v.LastSubsAt != 0 || runs[0].State != "running" {
		t.Fatal("partial finalization committed")
	}
	_, _ = st.DB.Exec(`DROP TRIGGER fail_event`)
	if err = st.FinishCollectionRun(r.ID, "complete", nil, CollectionFreshness{Subtitles: true}, events); err != nil {
		t.Fatal(err)
	}
}
func TestInterruptedCollectionNeverAdvancesFreshness(t *testing.T) {
	st, r := collectionFixture(t)
	_ = st.BeginCollectionComponent(r.ID, 2, "danmaku", r.Epoch)
	if err := st.RecoverCollectionRuns(); err != nil {
		t.Fatal(err)
	}
	runs, _ := st.CollectionRuns("BVrun", 10)
	v, _ := st.GetVideo("BVrun")
	if runs[0].State != "interrupted" || runs[0].Components[0].State != "interrupted" || v.LastDanmakuAt != 1 {
		t.Fatal("recovery fabricated completion")
	}
}

func TestRoundFinalizerCannotInventComponentSuccess(t *testing.T) {
	st, r := collectionFixture(t)
	if err := st.BeginCollectionComponent(r.ID, 2, "subtitles", r.Epoch); err != nil {
		t.Fatal(err)
	}
	if err := st.FinishCollectionRun(r.ID, "complete", nil, CollectionFreshness{Subtitles: true}, nil); err == nil {
		t.Fatal("finalizer converted an unfinished component into evidence")
	}
	runs, err := st.CollectionRuns("BVrun", 10)
	if err != nil || runs[0].State != "running" || runs[0].Components[0].State != "running" || runs[0].Components[0].StructuredAt != 0 {
		t.Fatal("rejected finalization changed the audit", runs, err)
	}
	if err := st.FinishCollectionRun(r.ID, "partial", errors.New("interrupted stage"), CollectionFreshness{Subtitles: true}, nil); err != nil {
		t.Fatal(err)
	}
	runs, err = st.CollectionRuns("BVrun", 10)
	v, videoErr := st.GetVideo("BVrun")
	if err != nil || videoErr != nil || runs[0].Components[0].State != "failed" || v.LastSubsAt != 0 {
		t.Fatal("incomplete stage lost its failure or advanced freshness", runs, err, videoErr)
	}
	if err := st.BeginCollectionComponent(r.ID, 3, "subtitles", r.Epoch); err == nil {
		t.Fatal("a completed round accepted another component")
	}
}

func TestComponentStartRejectsMissingRoundAndWrongEpoch(t *testing.T) {
	st, r := collectionFixture(t)
	if err := st.BeginCollectionComponent(r.ID+1, 0, "metadata", r.Epoch); err == nil {
		t.Fatal("missing round reported a successful start")
	}
	if err := st.BeginCollectionComponent(r.ID, 0, "metadata", r.Epoch+1); err == nil {
		t.Fatal("different epoch reported a successful start")
	}
}
