package store

import (
	"path/filepath"
	"testing"
)

func TestIndependentReviewEmbeddingProvenance(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err = st.AddEmbedding("video", "BVfixture", "shared-model", []float32{1, 0}, "plugin:first"); err != nil {
		t.Fatal(err)
	}
	if err = st.AddEmbedding("video", "BVfixture", "shared-model", []float32{0, 1}, "plugin:second"); err != nil {
		t.Fatal(err)
	}
	var origin, vector string
	var rows int
	if err = st.DB.QueryRow(`SELECT COUNT(*),origin,CAST(vec AS TEXT) FROM embeddings WHERE entity_id='BVfixture'`).Scan(&rows, &origin, &vector); err != nil {
		t.Fatal(err)
	}
	t.Logf("rows=%d origin=%s vector=%s", rows, origin, vector)
	if rows == 1 && origin == "plugin:first" && vector == "[0,1]" {
		t.Fatalf("second producer replaced vector bytes while provenance still credits the first")
	}
}
