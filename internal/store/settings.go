package store

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/secret"
)

// seal locks the cookies of a download, because they can hold a login. Without a
// lock they are not written at all, and only a restart of Cosmic loses them.
func seal(access *model.Access) []byte {
	if access == nil {
		return nil
	}
	text, err := json.Marshal(access)
	if err != nil {
		return nil
	}
	sealed, err := secret.Seal(text)
	if err != nil {
		return nil
	}
	return sealed
}

func unseal(sealed []byte) *model.Access {
	if len(sealed) == 0 {
		return nil
	}
	access := &model.Access{}
	if text, err := secret.Open(sealed); err != nil || json.Unmarshal(text, access) != nil {
		return nil
	}
	return access
}

// Settings fills in what was saved and leaves the rest as it is.
func (s *Store) Settings(settings *model.Settings) error {
	rows, err := s.db.Query("SELECT key, value FROM settings")
	if err != nil {
		return err
	}
	defer rows.Close()
	saved := map[string]json.RawMessage{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return err
		}
		saved[key] = json.RawMessage(value)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	text, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(text, settings); err != nil {
		return err
	}
	settings.ProxyPassword = unsealText(settings.ProxyPassword)
	return nil
}

func sealText(text string) string {
	if text == "" {
		return ""
	}
	sealed, err := secret.Seal([]byte(text))
	if err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(sealed)
}

func unsealText(sealed string) string {
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil || len(raw) == 0 {
		return ""
	}
	text, err := secret.Open(raw)
	if err != nil {
		return ""
	}
	return string(text)
}

// SaveSettings writes the password of the proxy so that only this person can read it.
func (s *Store) SaveSettings(settings model.Settings) error {
	settings.ProxyPassword = sealText(settings.ProxyPassword)
	text, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(text, &values); err != nil {
		return err
	}
	return s.change(func(tx *sql.Tx) error {
		for key, value := range values {
			if _, err := tx.Exec("INSERT OR REPLACE INTO settings VALUES (?, ?)", key, string(value)); err != nil {
				return err
			}
		}
		return nil
	})
}
