package store

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestEverythingComesBack(t *testing.T) {
	// The odd name checks that the path is escaped for SQLite.
	path := filepath.Join(t.TempDir(), "a #1 & 100% ü.db")
	s := open(t, path)
	d := &model.Download{URL: "https://a.com/b.mp4", Name: "b.mp4", Folder: `C:\x`, Status: model.Queued, AddedAt: 5, SpeedLimit: new(int64(0))}
	other := &model.Download{URL: "https://a.com/c.zip", Name: "c.zip", Folder: `C:\x`, Status: model.Queued, AddedAt: 4, StartAt: new(int64(99)), OneByOne: true}
	check(t, s.Add([]*model.Download{d, other}))
	d.Status, d.Size, d.Received, d.Resumable = model.Failed, new(int64(100)), 30, true
	d.ETag, d.LastModified, d.Path, d.Connections, d.Seconds, d.PeakSpeed = `"x"`, "now", `C:\x\b.mp4.cosmic`, 3, 1.5, 9.5
	d.Failure = &model.Failure{Message: "No", Advice: "Yes"}
	d.Parts = []model.Part{{ID: 0, Start: 0, Length: 50, Received: 30}, {ID: 1, Start: 50, Length: 50}}
	d.StartAt, d.OneByOne = new(int64(77)), true
	d.Access = &model.Access{Referrer: "https://a.com/", Cookies: []model.Cookie{{Name: "session", Value: "very-secret", Domain: ".a.com"}}}
	d.Security = &model.Security{Rating: model.Unsure, Title: "Unknown publisher", Detail: "Nobody signed it."}
	d.Kind, other.Kind = "video", "archive"
	check(t, s.Save(*d))
	check(t, s.Close())

	s = open(t, path)
	list, err := s.Downloads()
	check(t, err)
	other.Parts = []model.Part{}
	if len(list) != 2 || !reflect.DeepEqual(list[0], other) || !reflect.DeepEqual(list[1], d) {
		t.Errorf("got %+v and %+v", list[0], list[1])
	}

	check(t, s.Remove([]string{d.ID}))
	check(t, s.Save(*d))
	if list, _ = s.Downloads(); len(list) != 1 {
		t.Error("saving brought back a removed download")
	}
	var parts int
	check(t, s.db.QueryRow("SELECT count(*) FROM parts").Scan(&parts))
	if parts != 0 {
		t.Error("parts of a removed download stayed")
	}
}

func TestPartsWithoutADownload(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "x.db"))
	_, err := s.db.Exec("PRAGMA foreign_keys = 0; INSERT INTO parts VALUES (9, 0, 1, 1)")
	check(t, err)
	if _, err := s.Downloads(); err != nil {
		t.Error(err)
	}
}

func TestSettings(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "x.db"))
	want := model.DefaultSettings(`D:\In`)
	want.SpeedLimit, want.Theme, want.NotifyWhenFailed = 1<<40, "dark", false
	check(t, s.SaveSettings(want))
	_, err := s.db.Exec("DELETE FROM settings WHERE key = 'tries'")
	check(t, err)
	got := model.DefaultSettings("other")
	check(t, s.Settings(&got))
	if got != want {
		t.Errorf("got %+v", got)
	}
}

func TestHistory(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "x.db"))
	check(t, s.AddHour(model.HourRecord{At: 100, Bytes: 5, Seconds: 1, PeakSpeed: 7}))
	check(t, s.AddHour(model.HourRecord{At: 100, Bytes: 6, Seconds: 2, PeakSpeed: 3}))
	check(t, s.AddHour(model.HourRecord{At: 50, Bytes: 1, Seconds: 1, PeakSpeed: 1}))
	file := model.FileRecord{Name: "a", URL: "b", Kind: "other", Size: 1, Seconds: 2, PeakSpeed: 3, FinishedAt: 120}
	check(t, s.AddFile(file))
	h, err := s.History(100)
	check(t, err)
	want := model.History{Files: []model.FileRecord{file}, Hours: []model.HourRecord{{At: 100, Bytes: 11, Seconds: 3, PeakSpeed: 7}}}
	if !reflect.DeepEqual(h, want) {
		t.Errorf("got %+v", h)
	}
	check(t, s.ClearHistory())
	if h, _ = s.History(0); len(h.Files)+len(h.Hours) != 0 {
		t.Error("history stayed")
	}
}

func TestHosts(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "x.db"))
	if count, err := s.Connections("a.com"); count != 0 || err != nil {
		t.Errorf("got %d, %v", count, err)
	}
	check(t, s.SaveConnections("a.com", 4))
	check(t, s.SaveConnections("a.com", 12))
	if count, _ := s.Connections("a.com"); count != 12 {
		t.Errorf("got %d", count)
	}
}
