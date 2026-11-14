package app

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

func TestVisibleFailureHTTPRetryJourney(t *testing.T) {
	a := newTestApp(t)
	bvid, comment := configureJourneyUpstream(t, a)
	srv, client := journeyHTTP(t, a)
	if _, err := a.St.DB.Exec(`CREATE TRIGGER fail_archive BEFORE INSERT ON jobs WHEN NEW.type='archive' BEGIN SELECT RAISE(ABORT,'queue temporarily unavailable fixture'); END`); err != nil {
		t.Fatal(err)
	}
	resp, err := client.Post(srv.URL+"/api/v1/add", "application/json", strings.NewReader(`{"input":"`+bvid+`","download":false,"sync_mode":"once","confirm_hot":true}`))
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal("source add failed", resp.StatusCode)
	}
	var original int64
	if err := a.St.DB.QueryRow(`SELECT id FROM jobs WHERE type='sync_source'`).Scan(&original); err != nil {
		t.Fatal(err)
	}
	if err := a.Mgr.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	wait := func(id int64, state string) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			job, err := a.St.GetJob(id)
			if err != nil {
				t.Fatal(err)
			}
			if job.State == state {
				return
			}
			if time.Now().After(deadline) || (state == "done" && job.State == "failed") {
				t.Fatalf("job %d expected %s, got %+v", id, state, job)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	wait(original, "failed")
	failed, err := a.St.GetJob(original)
	if err != nil || !strings.Contains(failed.Error, "queue archive for "+bvid) {
		t.Fatal("failure context missing", failed, err)
	}
	var sourceID int64
	if err := a.St.DB.QueryRow(`SELECT id FROM sources WHERE ext_id=?`, bvid).Scan(&sourceID); err != nil {
		t.Fatal(err)
	}
	source, err := a.St.GetSource(sourceID)
	if err != nil || !source.Watch || source.LastSyncAt != 0 {
		t.Fatal("failed source was not retryable", source, err)
	}
	resp, err = client.Get(srv.URL + "/api/v1/jobs?state=failed")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != 200 || !strings.Contains(string(body), "queue archive for "+bvid) {
		t.Fatal("failure unavailable to user", resp.StatusCode, err)
	}
	if _, err := a.St.DB.Exec(`DROP TRIGGER fail_archive`); err != nil {
		t.Fatal(err)
	}
	resp, err = client.Post(fmt.Sprintf("%s/api/v1/jobs/%d/retry", srv.URL, original), "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	var retried struct {
		Job int64 `json:"job"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&retried); err != nil || resp.StatusCode != 200 || retried.Job == 0 || retried.Job == original {
		t.Fatal("HTTP retry did not create a distinct job", retried, err)
	}
	resp.Body.Close()
	wait(retried.Job, "done")
	var archiveID int64
	if err := a.St.DB.QueryRow(`SELECT id FROM jobs WHERE type='archive'`).Scan(&archiveID); err != nil {
		t.Fatal(err)
	}
	wait(archiveID, "done")
	var archives int
	if err := a.St.DB.QueryRow(`SELECT COUNT(*) FROM jobs WHERE type='archive'`).Scan(&archives); err != nil || archives != 1 {
		t.Fatal("retry duplicated children", archives, err)
	}
	audit, err := a.St.GetJob(original)
	if err != nil || audit.State != "failed" || audit.Error != failed.Error {
		t.Fatal("retry erased the failure audit", audit, err)
	}
	comments, err := a.St.ListComments(bvid, "", 10, 0)
	if err != nil || len(comments) != 1 || comments[0].Content != comment {
		t.Fatal("retry collected wrong result", comments, err)
	}
	source, err = a.St.GetSource(sourceID)
	if err != nil || source.Watch || source.LastSyncAt == 0 {
		t.Fatal("recovered once source not completed", source, err)
	}
}
