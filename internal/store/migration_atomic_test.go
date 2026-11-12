package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestLegacyMigrationFailureRollsBackAllRepairs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE schema_meta(k TEXT PRIMARY KEY,v TEXT);CREATE TRIGGER fail_baseline BEFORE INSERT ON schema_meta WHEN new.k='schema' BEGIN SELECT RAISE(FAIL,'injected late baseline failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	if st, err := Open(path); err == nil {
		st.Close()
		t.Fatal("late migration failure was ignored")
	}
	db, err = sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err = db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name NOT IN('schema_meta','sqlite_sequence')`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("partial schema survived rollback: %d tables", count)
	}
	if _, err = db.Exec(`DROP TRIGGER fail_baseline`); err != nil {
		t.Fatal(err)
	}
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u, err := st.GetUserByUsername("admin")
	if err != nil {
		t.Fatal(err)
	}
	if u.PassHash != "" || u.Salt != "" {
		t.Fatal("migration created usable default administrator credentials")
	}
}
