package video

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// saved is what is needed to continue later.
type saved struct {
	Format string       `json:"format"`
	Info   fetch.Info   `json:"info"`
	Parts  []model.Part `json:"parts"`
	// Pieces is the number of pieces in a stream, or 0 for a whole file.
	Pieces   int   `json:"pieces"`
	Done     int   `json:"done"`
	Bytes    int64 `json:"bytes"`
	Complete bool  `json:"complete"`
}

// record is the content of recordFile.
type record struct {
	// Link is there because every video of a site has formats with the same names.
	Link    string           `json:"link"`
	Quality string           `json:"quality"`
	Streams map[string]saved `json:"streams"`
}

// before reads what an earlier run noted about this video.
func (d *Download) before() record {
	var found record
	text, err := os.ReadFile(filepath.Join(d.options.Folder, recordFile))
	if err == nil {
		err = json.Unmarshal(text, &found)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Println("could not read the progress of a video:", err)
	}
	if err != nil || found.Link != d.options.Link || found.Quality != d.options.Quality {
		return record{}
	}
	for name := range found.Streams {
		if _, err := os.Stat(filepath.Join(d.options.Folder, name)); err != nil {
			delete(found.Streams, name)
		}
	}
	return found
}

// keep chooses like page.choose, but stays with the formats that an earlier run
// began. YouTube does not offer the same ones every time.
func (r record) keep(p *page, quality string) (picture, sound *format) {
	picture, sound = p.choose(quality)
	begun := func(name string) *format {
		if known := r.Streams[name]; known.Bytes > 0 {
			return p.last(func(f *format) bool { return f.ID == known.Format })
		}
		return nil
	}
	if f := begun(pictureFile); f != nil && picture != nil {
		picture = f
		if f.hasAudio() {
			return picture, nil
		}
		if sound == nil {
			sound = p.sound()
		}
	}
	if f := begun(soundFile); f != nil && sound != nil {
		sound = f
	}
	return picture, sound
}

// Save notes how far each stream is and then flushes the files, in this order,
// so the note never promises bytes that are not on the disk.
func (d *Download) Save() error {
	d.saving.Lock()
	defer d.saving.Unlock()
	d.mu.Lock()
	record := record{Link: d.options.Link, Quality: d.options.Quality, Streams: map[string]saved{}}
	files := []*os.File{}
	for _, s := range d.streams {
		s.note()
		record.Streams[s.name] = s.saved
		if s.file != nil {
			files = append(files, s.file)
		}
	}
	d.mu.Unlock()
	if len(record.Streams) == 0 {
		return nil
	}
	for _, file := range files {
		if err := file.Sync(); err != nil && !errors.Is(err, os.ErrClosed) {
			return err
		}
	}
	text, err := json.Marshal(record)
	if err != nil {
		return err
	}
	path := filepath.Join(d.options.Folder, recordFile)
	file, err := os.Create(path + ".new")
	if err != nil {
		return err
	}
	_, err = file.Write(text)
	if err := errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// note takes over the progress of a running stream. Call it with the lock.
func (s *stream) note() {
	switch {
	case s.whole != nil:
		progress := s.whole.Progress()
		s.saved.Info, s.saved.Parts = progress.Info, progress.Parts
		s.saved.Bytes = progress.Received
	case s.pieces != nil:
		s.saved.Done, s.saved.Bytes = s.pieces.Written()
	}
}
