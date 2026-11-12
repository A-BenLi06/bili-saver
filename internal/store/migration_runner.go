package store

import "database/sql"

// Schema repairs use one executor so every legacy DDL, backfill and marker
// participates in the same transaction, including the older nested migrations.
type schemaExecutor interface {
	Exec(string, ...any) (sql.Result, error)
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}
type schemaMigrator struct{ DB schemaExecutor }

func (s *Store) schemaTransaction(work func(*schemaMigrator) error) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = work(&schemaMigrator{DB: tx}); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) migrateLegacy() error {
	return s.schemaTransaction(func(m *schemaMigrator) error { return m.legacy() })
}
func (s *Store) migrateCommentFTS() error {
	return s.schemaTransaction(func(m *schemaMigrator) error { return m.migrateCommentFTS() })
}
