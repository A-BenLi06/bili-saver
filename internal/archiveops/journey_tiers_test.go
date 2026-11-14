package archiveops

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bili-saver/internal/assets"
	"bili-saver/internal/store"
)

func TestRecoveryJourneyTiers(t *testing.T) {
	for _, tier := range []struct {
		name                  string
		parts, comments, jobs int
	}{{"small", 2, 8, 8}, {"typical", 8, 512, 128}, {"stress", 32, 5001, 5001}} {
		t.Run(tier.name, func(t *testing.T) {
			ctx := context.Background()
			root := fixture(t)
			st, err := store.Open(filepath.Join(root, "bili-saver.db"))
			if err != nil {
				t.Fatal(err)
			}
			service := assets.Service{Store: st, Root: root}
			for part := 2; part <= tier.parts; part++ {
				if err := st.UpsertPage(&store.Page{Bvid: "BVfixture", Cid: int64(part), Page: part, Part: fmt.Sprint(part)}); err != nil {
					t.Fatal(err)
				}
				key := filepath.Join("media", "BVfixture", fmt.Sprintf("p%d", part), "part.mp4")
				if err := os.MkdirAll(filepath.Dir(filepath.Join(root, key)), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, key), []byte(fmt.Sprintf("part-%d", part)), 0600); err != nil {
					t.Fatal(err)
				}
				if _, err := service.IndexLegacy(ctx, filepath.Join(root, key), store.Asset{Bvid: "BVfixture", Cid: int64(part), Role: "video", Origin: "bilibili", Provenance: "tier fixture"}); err != nil {
					t.Fatal(err)
				}
				if part == tier.parts { // Preserve the incomplete archive for forensic recovery.
					if err := os.Remove(filepath.Join(root, key)); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := st.UpsertPage(&store.Page{Bvid: "BVfixture", Cid: 99999, Page: 1, Part: "retained historical CID"}); err != nil {
				t.Fatal(err)
			}
			var current []*store.Page
			for part := 1; part <= tier.parts; part++ {
				current = append(current, &store.Page{Bvid: "BVfixture", Cid: int64(part), Page: part})
			}
			if err := st.ObservePages("BVfixture", current, 10); err != nil {
				t.Fatal(err)
			}
			content := strings.Repeat("long comment: 世界\n", 128)
			tx, err := st.DB.Begin()
			if err != nil {
				t.Fatal(err)
			}
			for i := 1; i <= tier.comments; i++ {
				if _, err := tx.Exec(`INSERT INTO comments(rpid,bvid,content,status,first_seen_at,last_seen_at,deleted_at) VALUES(?,'BVfixture',?,'deleted',1,2,42)`, i, content); err != nil {
					t.Fatal(err)
				}
			}
			for i := 1; i <= tier.jobs; i++ {
				state := "queued"
				if i%3 == 0 {
					state = "running"
				}
				if _, err := tx.Exec(`INSERT INTO jobs(type,payload_json,state,created_at,updated_at) VALUES('tier-fixture','{}',?,1,1)`, state); err != nil {
					t.Fatal(err)
				}
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			if err := st.Close(); err != nil {
				t.Fatal(err)
			}
			before, _, err := assets.Digest(ctx, filepath.Join(root, "bili-saver.db"))
			if err != nil {
				t.Fatal(err)
			}
			backup := filepath.Join(t.TempDir(), "backup")
			if _, err := Backup(ctx, root, backup); err != nil {
				t.Fatal(err)
			}
			destination := filepath.Join(t.TempDir(), "new directory 世界")
			if err := Restore(ctx, backup, destination); err != nil {
				t.Fatal(err)
			}
			report, err := Check(ctx, destination)
			if err != nil || !report.DatabaseOK {
				t.Fatal(report, err)
			}
			missing := 0
			for _, issue := range report.Issues {
				if issue.Kind == "asset" {
					missing++
				} else if issue.Kind != "historical-parts" {
					t.Fatal("unrelated recovery issue", issue)
				}
			}
			if missing != 1 {
				t.Fatal("missing asset not accurately diagnosed", report.Issues)
			}
			st, err = store.Open(filepath.Join(destination, "bili-saver.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			var count int
			if err := st.DB.QueryRow(`SELECT COUNT(*) FROM comments WHERE content=? AND status='deleted' AND deleted_at=42`, content).Scan(&count); err != nil || count != tier.comments {
				t.Fatal("historical long comments lost", count, err)
			}
			if err := st.DB.QueryRow(`SELECT COUNT(*) FROM pages WHERE bvid='BVfixture'`).Scan(&count); err != nil || count != tier.parts+1 {
				t.Fatal("part history lost", count, err)
			}
			if err := st.DB.QueryRow(`SELECT COUNT(*) FROM current_pages WHERE bvid='BVfixture' AND cid=page`).Scan(&count); err != nil || count != tier.parts {
				t.Fatal("current part projection changed", count, err)
			}
			indexed, err := st.Assets("BVfixture")
			if err != nil || len(indexed) != tier.parts {
				t.Fatal("asset identities lost", len(indexed), err)
			}
			verified := 0
			for _, asset := range indexed {
				if asset.Cid == int64(tier.parts) {
					continue
				}
				if err := (assets.Service{Store: st, Root: destination}).Verify(ctx, &asset); err != nil {
					t.Fatal("present asset changed", err)
				}
				verified++
			}
			if verified != tier.parts-1 {
				t.Fatal("incorrect media coverage", verified)
			}
			jobs, err := st.RecoverQueuedJobs()
			if err != nil || len(jobs) != tier.jobs {
				t.Fatal("backlog lost after reopen", len(jobs), err)
			}
			after, _, err := assets.Digest(ctx, filepath.Join(root, "bili-saver.db"))
			if err != nil || before != after {
				t.Fatal("source archive changed", err)
			}
		})
	}
}
