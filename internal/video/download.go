package video

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/tools"
)

// The files in the folder of an unfinished video. Clean removes only these.
const (
	pictureFile = "picture.part"
	soundFile   = "sound.part"
	joinedFile  = "joined.part"
	recordFile  = "progress.json"
)

// Clean removes the folder of an unfinished video, and nothing that Cosmic did
// not put there.
func Clean(folder string) error {
	var problem error
	for _, name := range []string{pictureFile, soundFile, joinedFile, recordFile, recordFile + ".new"} {
		if err := os.Remove(filepath.Join(folder, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			problem = errors.Join(problem, err)
		}
	}
	if err := os.Remove(folder); err != nil && !errors.Is(err, os.ErrNotExist) {
		problem = errors.Join(problem, err)
	}
	return problem
}

type Options struct {
	Link, Quality string
	// Access is how a browser has asked for the link, or nil.
	Access *model.Access
	// Folder exists and is only for this video. What an earlier run left in it is used.
	Folder string
	// Named is called with the title of the video and its final extension.
	Named       func(title, extension string)
	Connections int
	Tries       int
	Limiter     *fetch.Limiter
}

// Download gets one video from a page. It has the methods of fetch.Transfer.
type Download struct {
	reader  *Reader
	options Options
	// saving keeps two notes from being written at the same time.
	saving sync.Mutex

	mu      sync.Mutex
	step    model.Step
	limiter *fetch.Limiter
	// connections is the number the person chose, or 0.
	connections int
	streams     []*stream
}

// stream is the picture, the sound, or both in one file.
type stream struct {
	format *format
	name   string
	file   *os.File
	// about is the size as far as the page knows it.
	about int64
	saved saved
	// One of these is set while it runs.
	whole  *fetch.Transfer
	pieces *fetch.Pieces
}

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

func New(reader *Reader, options Options) *Download {
	return &Download{reader: reader, options: options, limiter: options.Limiter, connections: options.Connections, step: model.Preparing}
}

// Run downloads until the video is complete, and returns the path of the file.
func (d *Download) Run(ctx context.Context) (string, error) {
	page, at, err := d.reader.read(ctx, d.options.Link, d.options.Access, freshFor)
	if err != nil {
		return "", err
	}
	for renewed := 0; ; renewed++ {
		before := d.Progress().Received
		path, err := d.run(ctx, page)
		if err == nil || ctx.Err() != nil {
			return path, err
		}
		// The addresses of the files expire. The page then has new ones.
		var status *fetch.StatusError
		if !errors.As(err, &status) || status.Code >= 500 || status.Code == http.StatusTooManyRequests {
			return "", err
		}
		moved := d.Progress().Received > before
		if renewed == 3 || renewed > 0 && !moved && time.Since(at) < time.Minute {
			return "", failure("%s refused to send this video.", "Try again later. If it keeps happening, update the video tools in Settings, Video sites.", siteOf(d.options.Link))
		}
		d.setStep(model.Preparing)
		if page, at, err = d.reader.read(ctx, d.options.Link, d.options.Access, 0); err != nil {
			return "", err
		}
	}
}

func (d *Download) run(ctx context.Context, page *page) (string, error) {
	before := d.before()
	picture, sound := before.keep(page, d.options.Quality)
	extension := extensionFor(picture, sound)
	d.options.Named(page.name(), extension)

	streams := []*stream{}
	if picture != nil {
		streams = append(streams, &stream{format: picture, name: pictureFile, about: picture.about(page.Duration)})
	}
	if sound != nil {
		streams = append(streams, &stream{format: sound, name: soundFile, about: sound.about(page.Duration)})
	}
	if len(streams) == 0 {
		return "", failure("Cosmic found no video at this link on %s.", "Open the video itself, then copy its link.", siteOf(d.options.Link))
	}
	for _, s := range streams {
		s.saved = saved{Format: s.format.ID}
		if known := before.Streams[s.name]; known.Format == s.format.ID {
			s.saved = known
		}
	}
	defer func() {
		if err := d.Save(); err != nil {
			log.Println("could not save the progress of a video:", err)
		}
		d.closeFiles()
	}()
	if err := waitFor(ctx, streams); err != nil {
		return "", err
	}
	d.mu.Lock()
	d.streams, d.step = streams, ""
	d.mu.Unlock()

	for _, s := range streams {
		if s.saved.Complete {
			continue
		}
		if err := d.fetch(ctx, s); err != nil {
			return "", err
		}
		if err := d.Save(); err != nil {
			return "", &fetch.WriteError{Err: err}
		}
	}
	d.closeFiles()

	from := filepath.Join(d.options.Folder, streams[0].name)
	only := streams[0].format
	if len(streams) == 1 && streams[0].saved.Pieces == 0 && complete(only, d.options.Quality, extension) {
		return from, nil
	}
	return d.join(ctx, streams, extension)
}

// longestWait is for a clock that was changed meanwhile, or a site that is not worth it.
const longestWait = time.Minute

// waitFor returns when the site sends all the streams that are still missing.
func waitFor(ctx context.Context, streams []*stream) error {
	wait := time.Duration(0)
	for _, s := range streams {
		if !s.saved.Complete {
			wait = max(wait, time.Until(time.UnixMilli(int64(s.format.AvailableAt*1000))))
		}
	}
	if wait <= 0 {
		return ctx.Err()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(min(wait, longestWait)):
		return nil
	}
}

// complete tells whether a file is fine as it came from the site.
func complete(f *format, quality, extension string) bool {
	if !strings.EqualFold("."+f.Extension, extension) {
		return false
	}
	switch extension {
	case ".mp4":
		// Without sound of its own, it is a DASH stream that some players dislike.
		return quality != Audio && f.hasVideo() && f.hasAudio()
	case ".mp3":
		return !f.hasVideo()
	}
	return false
}

// extensionFor picks a container that can hold both without converting them.
func extensionFor(picture, sound *format) string {
	if picture == nil {
		switch codec := strings.ToLower(sound.Audio); {
		case strings.HasPrefix(codec, "mp3"), codec == "" && sound.Extension == "mp3":
			return ".mp3"
		case strings.HasPrefix(codec, "opus"), codec == "" && sound.Extension == "webm":
			return ".opus"
		case strings.HasPrefix(codec, "vorbis"):
			return ".ogg"
		case strings.HasPrefix(codec, "flac"):
			return ".flac"
		}
		return ".m4a"
	}
	audio := picture.Audio
	if sound != nil {
		audio = sound.Audio
	}
	if strings.HasPrefix(picture.Video, "vp8") || strings.HasPrefix(audio, "vorbis") || picture.Video == "" && picture.Extension == "webm" {
		return ".mkv"
	}
	return ".mp4"
}

const inputs = "mov,mpegts,matroska,aac,mp3,ogg,flac,flv"

// join puts picture and sound into one file, and turns a stream into a normal
// file. Nothing is converted, so nothing gets worse and it takes seconds.
func (d *Download) join(ctx context.Context, streams []*stream, extension string) (string, error) {
	paths, ready := d.reader.tools.Paths()
	if !ready || paths.FFmpeg == "" {
		return "", ErrNoTools
	}
	d.setStep(model.Joining)
	defer d.setStep("")
	to := filepath.Join(d.options.Folder, joinedFile)
	size := int64(0)
	arguments := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}
	for _, s := range streams {
		from := filepath.Join(d.options.Folder, s.name)
		if info, err := os.Stat(from); err == nil {
			size += info.Size()
		}
		// The file comes from a stranger. A playlist in disguise would make FFmpeg open other files.
		arguments = append(arguments, "-protocol_whitelist", "file", "-format_whitelist", inputs, "-i", "file:"+from)
	}
	if err := disk.Room(d.options.Folder, size); err != nil {
		return "", err
	}
	switch {
	case len(streams) == 2:
		arguments = append(arguments, "-map", "0:v:0", "-map", "1:a:0")
	case streams[0].name == soundFile:
		arguments = append(arguments, "-map", "0:a:0")
	default:
		arguments = append(arguments, "-map", "0:v:0", "-map", "0:a?")
	}
	container := map[string]string{".mp4": "mp4", ".m4a": "ipod", ".mkv": "matroska", ".mp3": "mp3", ".opus": "ogg", ".ogg": "ogg", ".flac": "flac"}[extension]
	arguments = append(arguments, "-c", "copy", "-map_metadata", "-1", "-f", container, "file:"+to)
	if _, err := tools.Run(ctx, paths.FFmpeg, arguments...); err != nil {
		if ctx.Err() != nil {
			return "", err
		}
		log.Println("could not join a video:", err)
		return "", failure("The video from %s arrived, but its parts could not be joined.", "Choose another quality with Edit, then try again.", siteOf(d.options.Link))
	}
	return to, flush(to)
}

func flush(path string) error {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err == nil {
		err = errors.Join(file.Sync(), file.Close())
	}
	if err != nil {
		return &fetch.WriteError{Err: err}
	}
	return nil
}

// fetch downloads one stream, or the rest of it.
func (d *Download) fetch(ctx context.Context, s *stream) error {
	header := s.format.header()
	if s.format.Protocol == "http" || s.format.Protocol == "https" {
		return d.fetchWhole(ctx, s, header)
	}
	pieces, err := d.pieces(ctx, s.format, header)
	if err != nil {
		return d.explain(err)
	}
	file, size, err := d.open(s)
	if err != nil {
		return err
	}
	before := s.saved
	if before.Pieces != len(pieces) || size < before.Bytes {
		before = saved{Format: s.format.ID, Pieces: len(pieces)}
	}
	if err := file.Truncate(before.Bytes); err != nil {
		return &fetch.WriteError{Err: err}
	}
	if err := disk.Room(d.options.Folder, s.about-before.Bytes); err != nil {
		return err
	}
	d.mu.Lock()
	run := fetch.NewPieces(d.reader.client, fetch.PiecesOptions{
		Pieces: pieces, Header: header, File: file, Done: before.Done, Bytes: before.Bytes,
		Connections: d.connections, Tries: d.options.Tries, Limiter: d.limiter,
	})
	s.saved, s.pieces = before, run
	d.mu.Unlock()
	if err := run.Run(ctx); err != nil {
		return err
	}
	d.mu.Lock()
	s.saved.Complete = true
	d.mu.Unlock()
	return nil
}

// open opens the file of a stream and tells how long it is.
func (d *Download) open(s *stream) (*os.File, int64, error) {
	file, err := os.OpenFile(filepath.Join(d.options.Folder, s.name), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, 0, &fetch.WriteError{Err: err}
	}
	d.mu.Lock()
	s.file = file
	d.mu.Unlock()
	info, err := file.Stat()
	if err != nil {
		return nil, 0, &fetch.WriteError{Err: err}
	}
	return file, info.Size(), nil
}

func (d *Download) fetchWhole(ctx context.Context, s *stream, header http.Header) error {
	file, size, err := d.open(s)
	if err != nil {
		return err
	}
	options := fetch.Options{
		URL: s.format.URL, Header: header, Most: s.format.Options.Most, Tries: d.options.Tries,
		Open: func(info fetch.Info) (io.WriterAt, error) {
			if info.ContentType == "text/html" {
				return nil, failure("%s sent a page instead of the video.", "Try again later.", siteOf(d.options.Link))
			}
			return file, disk.Fit(file, max(info.Size, 0))
		},
	}
	if before := s.saved; before.Info.Resumable && len(before.Parts) > 0 && size == before.Info.Size {
		options.Info, options.Parts, options.File = before.Info, before.Parts, file
	}
	d.mu.Lock()
	options.Connections, options.Limiter = d.connections, d.limiter
	run := fetch.NewTransfer(d.reader.client, options)
	s.whole = run
	d.mu.Unlock()
	if err := run.Run(ctx); err != nil {
		var own *model.Failure
		if errors.As(err, &own) {
			return own
		}
		return err
	}
	if progress := run.Progress(); progress.Info.Size < 0 {
		// The size was not known, and a stream that broke may have left more behind.
		if err := file.Truncate(progress.Received); err != nil {
			return &fetch.WriteError{Err: err}
		}
	}
	d.mu.Lock()
	s.saved.Complete = true
	d.mu.Unlock()
	return nil
}

func (d *Download) pieces(ctx context.Context, f *format, header http.Header) ([]fetch.Piece, error) {
	if f.Protocol != "http_dash_segments" {
		return d.reader.client.Playlist(ctx, f.URL, header)
	}
	list := []fetch.Piece{}
	for _, one := range f.Fragments {
		link := one.URL
		if link == "" {
			link = f.Base + one.Path
		}
		list = append(list, fetch.Piece{URL: link, Seconds: one.Duration})
	}
	return list, nil
}

func (d *Download) explain(err error) error {
	switch {
	case errors.Is(err, fetch.ErrProtected):
		return failure("%s protects this video against copying.", "Cosmic cannot download it, and no update will change that.", siteOf(d.options.Link))
	case errors.Is(err, fetch.ErrLive):
		return failure("This is a live stream on %s.", "Cosmic can download it when it is over.", siteOf(d.options.Link))
	}
	return err
}

func (d *Download) setStep(step model.Step) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.step = step
}

func (d *Download) closeFiles() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, s := range d.streams {
		if s.file != nil {
			s.file.Close()
			s.file = nil
		}
	}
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

func (d *Download) SetLimiter(limiter *fetch.Limiter) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.limiter = limiter
	for _, s := range d.streams {
		if s.whole != nil {
			s.whole.SetLimiter(limiter)
		}
		if s.pieces != nil {
			s.pieces.SetLimiter(limiter)
		}
	}
}

func (d *Download) SetConnections(count int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.connections = count
	for _, s := range d.streams {
		if s.whole != nil {
			s.whole.SetConnections(count)
		}
		if s.pieces != nil {
			s.pieces.SetConnections(count)
		}
	}
}

// Step is what the download is busy with when it is not downloading.
func (d *Download) Step() model.Step {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.step
}

// The parts of the sound get other numbers than those of the picture.
const soundParts = 1 << 20

// Progress shows all streams as one file, one after the other. Its size is a
// guess until every server has said its own, and -1 without anything to go by.
func (d *Download) Progress() fetch.Progress {
	d.mu.Lock()
	defer d.mu.Unlock()
	all := fetch.Progress{Info: fetch.Info{Resumable: true}, Parts: []model.Part{}}
	known := len(d.streams) > 0
	for index, s := range d.streams {
		start, size := all.Info.Size, s.about
		one := s.progress()
		if one.Info.Size > 0 {
			size = one.Info.Size
		}
		for _, part := range one.Parts {
			part.ID += index * soundParts
			part.Start += start
			all.Parts = append(all.Parts, part)
		}
		all.Received += one.Received
		all.Speed += one.Speed
		all.Info.Size += max(size, one.Received)
		known = known && size > 0
	}
	if !known {
		all.Info.Size, all.Parts = -1, []model.Part{}
	}
	return all
}

// progress is how far one stream is, also when it is not running.
func (s *stream) progress() fetch.Progress {
	switch {
	case s.whole != nil:
		return s.whole.Progress()
	case s.pieces != nil:
		return s.pieces.Progress()
	}
	one := fetch.Progress{Received: s.saved.Bytes, Info: s.saved.Info, Parts: s.saved.Parts}
	if s.saved.Pieces > 0 && s.saved.Bytes > 0 {
		one.Parts = []model.Part{{Length: s.saved.Bytes, Received: s.saved.Bytes}}
		if s.saved.Complete {
			one.Info.Size = s.saved.Bytes
		}
	}
	return one
}
