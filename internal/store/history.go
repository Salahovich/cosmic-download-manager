package store

import (
	"database/sql"
	"errors"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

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
