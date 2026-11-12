package server

import (
	"bili-saver/internal/store"
	"encoding/json"
	"testing"
)

func TestVideoDetailExposesCollectionHistoryAndFailsClosed(t *testing.T) {
	s := linkFixture(t)
	r, err := s.Deps.St.BeginCollectionRun(linkBVID, 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Deps.St.FinishCollectionRun(r.ID, "partial", nil, store.CollectionFreshness{}, nil); err != nil {
		t.Fatal(err)
	}
	w := linkRequest(s, "GET", "/videos/"+linkBVID, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var body struct {
		Runs []store.CollectionRun `json:"collection_runs"`
	}
	if err = json.Unmarshal(w.Body.Bytes(), &body); err != nil || len(body.Runs) != 1 || body.Runs[0].State != "partial" {
		t.Fatal("history missing", w.Body.String(), err)
	}
	if _, err = s.Deps.St.DB.Exec(`DROP TABLE collection_runs`); err != nil {
		t.Fatal(err)
	}
	w = linkRequest(s, "GET", "/videos/"+linkBVID, nil)
	if w.Code != 503 {
		t.Fatal("audit storage failure was hidden", w.Code)
	}
}
