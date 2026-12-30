package store

import (
	"database/sql"
	"encoding/json"
	"strconv"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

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

// Downloads returns the whole list, oldest first.
func (s *Store) Downloads() ([]*model.Download, error) {
	rows, err := s.db.Query(`SELECT id, url, name, folder, path, status, size, received, resumable, etag,
		last_modified, connections, speed_limit, seconds, peak_speed, failure, advice, added_at, finished_at, quality, group_id,
		start_at, one_by_one, access, checksum, verdict, torrent, inside, security, agent FROM downloads ORDER BY added_at, id`)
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
			&d.AddedAt, &d.FinishedAt, &d.Quality, &d.Group, &d.StartAt, &d.OneByOne, &access, &d.Checksum, &d.Verdict, &torrent, &chosen, &security, &d.Agent); err != nil {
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
				start_at, one_by_one, access, checksum, torrent, inside, agent)
				VALUES (?, ?, ?, '', ?, ?, 0, ?, ?, ?, ?, ?, 0, 0, '', '', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				d.URL, d.Name, d.Folder, d.Status, d.Size, d.Resumable, d.ETag, d.LastModified, d.Connections, d.SpeedLimit, d.AddedAt, d.Quality, d.Group,
				d.StartAt, d.OneByOne, seal(d.Access), d.Checksum, noteOf(d.Torrent), chosen, d.Agent)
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
