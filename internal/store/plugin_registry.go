package store

import "encoding/json"

// Publish a complete validated registry snapshot, preserving user configuration
// and enabled state for existing plugins. Removed plugins cannot gain new work.
func (s *Store) SyncPluginRegistry(plugins []*PluginRow) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ids := []string{}
	for _, p := range plugins {
		if _, err = tx.Exec(`INSERT INTO plugins(id,version,enabled,manifest_json,config_json) VALUES(?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET version=excluded.version,manifest_json=excluded.manifest_json`, p.ID, p.Version, boolInt(p.Enabled), p.ManifestJSON, p.ConfigJSON); err != nil {
			return err
		}
		ids = append(ids, p.ID)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE plugins SET enabled=0 WHERE id NOT IN(SELECT value FROM json_each(?))`, string(encoded)); err != nil {
		return err
	}
	return tx.Commit()
}
