package app

import (
	"context"
	"encoding/json"
	"testing"

	"bili-saver/internal/config"
	"bili-saver/internal/store"
)

func TestSourceFailureRetryJourney(t *testing.T) {
	for _, mode := range []string{"new-archive", "existing-archive", "existing-stats", "personal_scanned", "last_sync_at", "watch"} {
		t.Run(mode, func(t *testing.T) {
			a := newTestApp(t)
			editTestConfig(a, func(c *config.Config) { c.Collector.AdaptiveSync = false })
			src := &store.Source{Type: "video", ExtID: "BV1xx411c7mD", Title: "once fixture", Watch: true, SyncMode: "once", Extra: "{}", AutoDownload: -1, CreatedAt: store.Now()}
			if _, err := a.St.UpsertSource(src); err != nil {
				t.Fatal(err)
			}
			kind := "archive"
			if mode == "existing-archive" || mode == "existing-stats" {
				now := store.Now()
				v := &store.Video{Bvid: src.ExtID, Status: "ok", FirstArchivedAt: 1, LastStatsAt: now, LastCommentsAt: now, LastDanmakuAt: now, LastSubsAt: now}
				if mode == "existing-archive" {
					v.LastCommentsAt = 0
				} else {
					v.LastStatsAt = 0
					kind = "touch_stats"
				}
				if err := a.St.UpsertVideo(v); err != nil {
					t.Fatal(err)
				}
			}
			trigger := `CREATE TRIGGER fail_source BEFORE INSERT ON jobs WHEN NEW.type='` + kind + `' BEGIN SELECT RAISE(ABORT,'queue unavailable fixture'); END`
			ackFault := mode == "personal_scanned" || mode == "last_sync_at" || mode == "watch"
			if ackFault {
				trigger = `CREATE TRIGGER fail_source BEFORE UPDATE OF ` + mode + ` ON sources BEGIN SELECT RAISE(ABORT,'source write unavailable fixture'); END`
			}
			if _, err := a.St.DB.Exec(trigger); err != nil {
				t.Fatal(err)
			}
			body, _ := json.Marshal(map[string]any{"source_id": src.ID})
			run := func() error {
				return a.jobSyncSource(context.Background(), &store.Job{PayloadJSON: string(body)}, func(float64, string) {})
			}
			if err := run(); err == nil {
				t.Fatal("required queue/state write failure was acknowledged as success")
			}
			saved, err := a.St.GetSource(src.ID)
			if err != nil || !saved.Watch || (!ackFault && saved.LastSyncAt != 0) {
				t.Fatal("source lost retryability", saved, err)
			}
			if _, err := a.St.DB.Exec(`DROP TRIGGER fail_source`); err != nil {
				t.Fatal(err)
			}
			if err := run(); err != nil {
				t.Fatal("retry did not recover", err)
			}
			saved, err = a.St.GetSource(src.ID)
			if err != nil || saved.Watch || saved.LastSyncAt == 0 {
				t.Fatal("successful retry not acknowledged", saved, err)
			}
			var count int
			if err := a.St.DB.QueryRow(`SELECT COUNT(*) FROM jobs WHERE type=?`, kind).Scan(&count); err != nil || count != 1 {
				t.Fatal("retry lost or duplicated child", count, err)
			}
		})
	}
}
