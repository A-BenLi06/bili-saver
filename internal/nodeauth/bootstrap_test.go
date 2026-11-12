package nodeauth

import (
	"bili-saver/internal/config"
	"bili-saver/internal/store"
	"path/filepath"
	"testing"
)

func TestBootstrapInitializesFreshIdentityAndRotatesLegacyPassword(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		t.Run(map[bool]string{false: "fresh", true: "legacy"}[legacy], func(t *testing.T) {
			root := t.TempDir()
			st, err := store.Open(filepath.Join(root, "test.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			before, _ := st.GetUserByUsername("admin")
			if legacy {
				salt := "legacy-fixture"
				if _, err = st.DB.Exec(`UPDATE users SET pass_hash=?,salt=? WHERE id=?`, store.HashPassword("bili-saver", salt), salt, before.ID); err != nil {
					t.Fatal(err)
				}
			} else if before.PassHash != "" {
				t.Fatal("fresh store has usable password")
			}
			vault, err := Open(root)
			if err != nil {
				t.Fatal(err)
			}
			cfg := config.Defaults()
			cfg.DataDir = root
			if err = vault.Bootstrap(st, cfg); err != nil {
				t.Fatal(err)
			}
			after, _ := st.GetUser(before.ID)
			if vault.value.ConsolePassword == "" || after.PassHash != store.HashPassword(vault.value.ConsolePassword, after.Salt) {
				t.Fatal("private recovery credential does not authenticate")
			}
			hash := after.PassHash
			if err = vault.Bootstrap(st, cfg); err != nil {
				t.Fatal(err)
			}
			after, _ = st.GetUser(before.ID)
			if after.PassHash != hash {
				t.Fatal("bootstrap replaced existing custom credential")
			}
		})
	}
}
