// Package store keeps downloads, settings and statistics in SQLite.
package store

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/secret"
	_ "modernc.org/sqlite"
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
`}

// inside is everything about a choice of files in an archive. It never changes,
// so it is only written once.
type inside struct {
	*model.Inside
	Plan model.Plan `json:"plan"`
}

func insideOf(d *model.Download) (string, error) {
	if d.Inside == nil {
		return "", nil
	}
	text, err := json.Marshal(inside{d.Inside, d.Inside.Plan})
	return string(text), err
}

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	pragmas := url.Values{"_pragma": {"journal_mode(WAL)", "synchronous(FULL)", "foreign_keys(1)", "busy_timeout(5000)"}}
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath()+"?"+pragmas.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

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

func (s *Store) change(work func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := work(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Downloads returns the whole list, oldest first.
func (s *Store) Downloads() ([]*model.Download, error) {
	rows, err := s.db.Query(`SELECT id, url, name, folder, path, status, size, received, resumable, etag,
		last_modified, connections, speed_limit, seconds, peak_speed, failure, advice, added_at, finished_at, quality, group_id,
		start_at, one_by_one, access, checksum, verdict, torrent, inside, security FROM downloads ORDER BY added_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []*model.Download{}
	byID := map[string]*model.Download{}
	for rows.Next() {
		d := &model.Download{Parts: []model.Part{}}
		var failure model.Failure
		var access []byte
		var torrent, chosen, security string
		if err := rows.Scan(&d.ID, &d.URL, &d.Name, &d.Folder, &d.Path, &d.Status, &d.Size, &d.Received, &d.Resumable, &d.ETag,
			&d.LastModified, &d.Connections, &d.SpeedLimit, &d.Seconds, &d.PeakSpeed, &failure.Message, &failure.Advice,
			&d.AddedAt, &d.FinishedAt, &d.Quality, &d.Group, &d.StartAt, &d.OneByOne, &access, &d.Checksum, &d.Verdict, &torrent, &chosen, &security); err != nil {
			return nil, err
		}
		if failure.Message != "" {
			d.Failure = &failure
		}
		d.Access = unseal(access)
		if torrent != "" {
			if err := json.Unmarshal([]byte(torrent), &d.Torrent); err != nil {
				return nil, err
			}
		}
		if chosen != "" {
			all := inside{Inside: &model.Inside{}}
			if err := json.Unmarshal([]byte(chosen), &all); err != nil {
				return nil, err
			}
			d.Inside = all.Inside
			d.Inside.Plan = all.Plan
		}
		if security != "" {
			if err := json.Unmarshal([]byte(security), &d.Security); err != nil {
				return nil, err
			}
		}
		d.Kind = d.FindKind()
		list = append(list, d)
		byID[d.ID] = d
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	parts, err := s.db.Query("SELECT download_id, start, length, received FROM parts ORDER BY download_id, start")
	if err != nil {
		return nil, err
	}
	defer parts.Close()
	for parts.Next() {
		var id string
		var part model.Part
		if err := parts.Scan(&id, &part.Start, &part.Length, &part.Received); err != nil {
			return nil, err
		}
		d := byID[id]
		if d == nil {
			continue
		}
		part.ID = len(d.Parts)
		d.Parts = append(d.Parts, part)
	}
	return list, parts.Err()
}

// Add saves new downloads and gives each its id.
func (s *Store) Add(downloads []*model.Download) error {
	return s.change(func(tx *sql.Tx) error {
		for _, d := range downloads {
			chosen, err := insideOf(d)
			if err != nil {
				return err
			}
			result, err := tx.Exec(`INSERT INTO downloads (url, name, folder, path, status, size, received, resumable, etag,
				last_modified, connections, speed_limit, seconds, peak_speed, failure, advice, added_at, quality, group_id,
				start_at, one_by_one, access, checksum, torrent, inside)
				VALUES (?, ?, ?, '', ?, ?, 0, ?, ?, ?, ?, ?, 0, 0, '', '', ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				d.URL, d.Name, d.Folder, d.Status, d.Size, d.Resumable, d.ETag, d.LastModified, d.Connections, d.SpeedLimit, d.AddedAt, d.Quality, d.Group,
				d.StartAt, d.OneByOne, seal(d.Access), d.Checksum, noteOf(d.Torrent), chosen)
			if err != nil {
				return err
			}
			id, err := result.LastInsertId()
			if err != nil {
				return err
			}
			d.ID = strconv.FormatInt(id, 10)
		}
		return nil
	})
}

// Save writes everything about downloads that are already in the list. It
// leaves out those that were removed in the meantime.
func (s *Store) Save(downloads ...model.Download) error {
	return s.change(func(tx *sql.Tx) error {
		for _, d := range downloads {
			var failure model.Failure
			if d.Failure != nil {
				failure = *d.Failure
			}
			result, err := tx.Exec(`UPDATE downloads SET url = ?, name = ?, folder = ?, path = ?, status = ?, size = ?,
				received = ?, resumable = ?, etag = ?, last_modified = ?, connections = ?, speed_limit = ?, seconds = ?,
				peak_speed = ?, failure = ?, advice = ?, finished_at = ?, quality = ?, group_id = ?,
				start_at = ?, one_by_one = ?, access = ?, checksum = ?, verdict = ?, torrent = ?, security = ? WHERE id = ?`,
				d.URL, d.Name, d.Folder, d.Path, d.Status, d.Size, d.Received, d.Resumable, d.ETag, d.LastModified,
				d.Connections, d.SpeedLimit, d.Seconds, d.PeakSpeed, failure.Message, failure.Advice, d.FinishedAt, d.Quality, d.Group,
				d.StartAt, d.OneByOne, seal(d.Access), d.Checksum, d.Verdict, noteOf(d.Torrent), securityOf(d.Security), d.ID)
			if err != nil {
				return err
			}
			if count, err := result.RowsAffected(); err != nil {
				return err
			} else if count == 0 {
				continue
			}
			if err := saveParts(tx, d); err != nil {
				return err
			}
		}
		return nil
	})
}

func securityOf(security *model.Security) string {
	if security == nil {
		return ""
	}
	text, err := json.Marshal(security)
	if err != nil {
		return ""
	}
	return string(text)
}

// noteOf leaves out what is only true while others are connected.
func noteOf(torrent *model.Torrent) string {
	if torrent == nil {
		return ""
	}
	lasting := *torrent
	lasting.Peers, lasting.Seeds, lasting.UploadSpeed = 0, 0, 0
	text, err := json.Marshal(lasting)
	if err != nil {
		return ""
	}
	return string(text)
}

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

func saveParts(tx *sql.Tx, d model.Download) error {
	if _, err := tx.Exec("DELETE FROM parts WHERE download_id = ?", d.ID); err != nil {
		return err
	}
	for _, part := range d.Parts {
		if _, err := tx.Exec("INSERT INTO parts VALUES (?, ?, ?, ?)", d.ID, part.Start, part.Length, part.Received); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Remove(ids []string) error {
	return s.change(func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.Exec("DELETE FROM downloads WHERE id = ?", id); err != nil {
				return err
			}
		}
		return nil
	})
}

// Groups returns all groups, oldest first.
func (s *Store) Groups() ([]*model.Group, error) {
	rows, err := s.db.Query("SELECT id, name, collapsed FROM groups ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []*model.Group{}
	for rows.Next() {
		g := &model.Group{}
		if err := rows.Scan(&g.ID, &g.Name, &g.Collapsed); err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	return groups, rows.Err()
}

// SaveGroups replaces all groups. There are never many.
func (s *Store) SaveGroups(groups []model.Group) error {
	return s.change(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM groups"); err != nil {
			return err
		}
		for _, g := range groups {
			if _, err := tx.Exec("INSERT INTO groups VALUES (?, ?, ?)", g.ID, g.Name, g.Collapsed); err != nil {
				return err
			}
		}
		return nil
	})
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

// Connections is the number that worked best with a server, or 0.
func (s *Store) Connections(host string) (count int, err error) {
	err = s.db.QueryRow("SELECT connections FROM hosts WHERE host = ?", host).Scan(&count)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return count, err
}

func (s *Store) SaveConnections(host string, count int) error {
	_, err := s.db.Exec("INSERT OR REPLACE INTO hosts VALUES (?, ?)", host, count)
	return err
}

func (s *Store) AddFile(f model.FileRecord) error {
	_, err := s.db.Exec("INSERT INTO files (name, url, kind, size, seconds, peak_speed, finished_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		f.Name, f.URL, f.Kind, f.Size, f.Seconds, f.PeakSpeed, f.FinishedAt)
	return err
}

// AddHour adds to what is already known about the hour.
func (s *Store) AddHour(h model.HourRecord) error {
	_, err := s.db.Exec(`INSERT INTO hours VALUES (?, ?, ?, ?) ON CONFLICT (at) DO UPDATE SET
		bytes = bytes + excluded.bytes, seconds = seconds + excluded.seconds, peak_speed = max(peak_speed, excluded.peak_speed)`,
		h.At, h.Bytes, h.Seconds, h.PeakSpeed)
	return err
}

// History returns the statistics since a time.
func (s *Store) History(since int64) (model.History, error) {
	history := model.History{Files: []model.FileRecord{}, Hours: []model.HourRecord{}}
	files, err := s.db.Query("SELECT name, url, kind, size, seconds, peak_speed, finished_at FROM files WHERE finished_at >= ? ORDER BY finished_at", since)
	if err != nil {
		return history, err
	}
	defer files.Close()
	for files.Next() {
		var f model.FileRecord
		if err := files.Scan(&f.Name, &f.URL, &f.Kind, &f.Size, &f.Seconds, &f.PeakSpeed, &f.FinishedAt); err != nil {
			return history, err
		}
		history.Files = append(history.Files, f)
	}
	if err := files.Err(); err != nil {
		return history, err
	}
	hours, err := s.db.Query("SELECT at, bytes, seconds, peak_speed FROM hours WHERE at >= ? ORDER BY at", since)
	if err != nil {
		return history, err
	}
	defer hours.Close()
	for hours.Next() {
		var h model.HourRecord
		if err := hours.Scan(&h.At, &h.Bytes, &h.Seconds, &h.PeakSpeed); err != nil {
			return history, err
		}
		history.Hours = append(history.Hours, h)
	}
	return history, hours.Err()
}

func (s *Store) ClearHistory() error {
	return s.change(func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM files; DELETE FROM hours")
		return err
	})
}
