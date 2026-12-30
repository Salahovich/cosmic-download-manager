package store

import (
	"database/sql"
	"errors"
	"strconv"
)

// Each entry moves the database one version up. Never change one that was released.
var migrations = []string{`
CREATE TABLE downloads (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	url TEXT NOT NULL,
	name TEXT NOT NULL,
	folder TEXT NOT NULL,
	path TEXT NOT NULL,
	status TEXT NOT NULL,
	size INTEGER,
	received INTEGER NOT NULL,
	resumable INTEGER NOT NULL,
	etag TEXT NOT NULL,
	last_modified TEXT NOT NULL,
	connections INTEGER NOT NULL,
	speed_limit INTEGER,
	seconds REAL NOT NULL,
	peak_speed REAL NOT NULL,
	failure TEXT NOT NULL,
	advice TEXT NOT NULL,
	added_at INTEGER NOT NULL,
	finished_at INTEGER
) STRICT;
CREATE TABLE parts (
	download_id INTEGER NOT NULL REFERENCES downloads ON DELETE CASCADE,
	start INTEGER NOT NULL,
	length INTEGER NOT NULL,
	received INTEGER NOT NULL,
	PRIMARY KEY (download_id, start)
) STRICT, WITHOUT ROWID;
CREATE TABLE hosts (
	host TEXT PRIMARY KEY,
	connections INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
CREATE TABLE settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
) STRICT, WITHOUT ROWID;
CREATE TABLE files (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL,
	url TEXT NOT NULL,
	kind TEXT NOT NULL,
	size INTEGER NOT NULL,
	seconds REAL NOT NULL,
	peak_speed REAL NOT NULL,
	finished_at INTEGER NOT NULL
) STRICT;
CREATE INDEX files_finished_at ON files (finished_at);
CREATE TABLE hours (
	at INTEGER PRIMARY KEY,
	bytes INTEGER NOT NULL,
	seconds REAL NOT NULL,
	peak_speed REAL NOT NULL
) STRICT;
`, `
ALTER TABLE downloads ADD COLUMN quality TEXT NOT NULL DEFAULT '';
`, `
ALTER TABLE downloads ADD COLUMN group_id TEXT NOT NULL DEFAULT '';
CREATE TABLE groups (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	collapsed INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
`, `
ALTER TABLE downloads ADD COLUMN start_at INTEGER;
ALTER TABLE downloads ADD COLUMN one_by_one INTEGER NOT NULL DEFAULT 0;
`, `
ALTER TABLE downloads ADD COLUMN access BLOB;
`, `
ALTER TABLE downloads ADD COLUMN checksum TEXT NOT NULL DEFAULT '';
ALTER TABLE downloads ADD COLUMN verdict TEXT NOT NULL DEFAULT '';
`, `
ALTER TABLE downloads ADD COLUMN torrent TEXT NOT NULL DEFAULT '';
`, `
ALTER TABLE downloads ADD COLUMN inside TEXT NOT NULL DEFAULT '';
`, `
ALTER TABLE downloads ADD COLUMN security TEXT NOT NULL DEFAULT '';
`, `
ALTER TABLE downloads ADD COLUMN agent TEXT NOT NULL DEFAULT '';
`}

func (s *Store) migrate() error {
	var version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > len(migrations) {
		return errors.New("this database was written by a newer Cosmic")
	}
	for ; version < len(migrations); version++ {
		err := s.change(func(tx *sql.Tx) error {
			if _, err := tx.Exec(migrations[version]); err != nil {
				return err
			}
			_, err := tx.Exec("PRAGMA user_version = " + strconv.Itoa(version+1))
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}
