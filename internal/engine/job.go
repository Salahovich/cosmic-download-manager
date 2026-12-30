package engine

import (
	"context"
	"errors"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/torrent"
	"github.com/Salahovich/cosmic-download-manager/internal/video"
)

// errStopped means that the person or a closing window ended the download.
var errStopped = errors.New("stopped")

// transfer is what the engine needs to know about a running download, whether it
// is one file or a video in several streams.
type transfer interface {
	Progress() fetch.Progress
	SetLimiter(*fetch.Limiter)
	SetConnections(int)
}

// job is a download that is running, or still busy stopping.
type job struct {
	cancel context.CancelCauseFunc
	done   chan struct{}
	// file belongs to the goroutine of the job.
	file *os.File

	// The lock of the engine protects the rest.
	transfer transfer
	// video is the same as transfer when a video from a page is downloaded.
	video *video.Download
	// torrent is the same as transfer when the files come from other people.
	torrent *torrent.Download
	// uploaded is what the torrent had given to others before this job.
	uploaded int64
	// moved is when the last bytes came.
	moved time.Time
	// safe is the progress that is surely on the disk.
	safe fetch.Progress
	// counted is how many bytes the statistics know about.
	counted int64
	// startOver throws the received bytes away, because the link is another one.
	startOver bool
}

func (e *Engine) start(d *model.Download) {
	ctx, cancel := context.WithCancelCause(context.Background())
	j := &job{cancel: cancel, done: make(chan struct{}), counted: d.Received, moved: time.Now()}
	j.safe = fetch.Progress{Received: d.Received, Parts: d.Parts}
	d.Status, d.Failure, d.StartAt, d.Step = model.Active, nil, nil, ""
	if d.Quality == "" && d.Path == "" && d.Torrent == nil && d.Inside == nil && video.IsPage(d.URL) {
		// It was added by a Cosmic that did not know video sites, or got a new link.
		d.Quality = video.CleanQuality(e.settings.VideoQuality)
		d.Name = disk.CleanName(videoName(d.Name, d.Quality))
		d.Kind = d.FindKind()
	}
	if len(e.jobs) == 0 {
		e.meter.last = time.Now()
	}
	e.jobs[d.ID] = j
	e.touch(d)
	copied := *d
	e.running.Go(func() {
		path, err := e.download(ctx, j, copied)
		e.finish(j, copied.ID, path, err)
	})
}

// stop ends a running download. The job sorts out the rest. Call it with the lock.
func (e *Engine) stop(d *model.Download, status model.Status) {
	d.Status, d.Speed, d.Parts = status, 0, still(d.Parts)
	if j := e.jobs[d.ID]; j != nil {
		j.cancel(errStopped)
	} else if !d.Resumable {
		d.Received = 0
	}
	e.touch(d)
}

// download runs until the file is in its place, and returns that place.
func (e *Engine) download(ctx context.Context, j *job, d model.Download) (string, error) {
	if d.Quality != "" {
		return e.downloadVideo(ctx, j, d)
	}
	if d.Torrent != nil {
		return e.downloadTorrent(ctx, j, d)
	}
	if d.Inside != nil {
		return e.downloadInside(ctx, j, d)
	}
	options := fetch.Options{URL: d.URL, Open: func(info fetch.Info) (io.WriterAt, error) { return e.open(j, d.ID, info) }}
	if file := reopen(d); file != nil {
		j.file = file
		options.File, options.Parts = file, d.Parts
		options.Info = fetch.Info{Size: *d.Size, Resumable: true, ETag: d.ETag, LastModified: d.LastModified}
	} else if d.Path != "" {
		removeUnfinished(d.Path)
	}
	known, err := e.store.Connections(hostOf(d.URL))
	if err != nil {
		log.Println("could not read what is known about a server:", err)
	}

	e.mu.Lock()
	now := e.find(d.ID)
	if now == nil {
		e.mu.Unlock()
		return "", errStopped
	}
	if j.file == nil {
		now.Received, now.Parts, j.counted, j.safe = 0, []model.Part{}, 0, fetch.Progress{}
	}
	options.Known, options.Tries = known, e.settings.Tries
	options.Connections, options.Limiter = e.connections(now), e.limiter(now)
	run := fetch.NewTransfer(e.client.As(d.Access), options)
	j.transfer = run
	e.mu.Unlock()

	if err := e.whileSaving(ctx, j, d.ID, func() error { return run.Run(ctx) }); err != nil {
		return "", err
	}
	return e.complete(j, d.ID)
}

// whileSaving notes the progress every few seconds while the work goes on, and
// once more when it broke off.
func (e *Engine) whileSaving(ctx context.Context, j *job, id string, work func() error) error {
	saving, stop := context.WithCancel(ctx)
	saved := make(chan struct{})
	go func() {
		defer close(saved)
		e.keepSaving(saving, j, id)
	}()
	err := work()
	stop()
	<-saved
	if err != nil {
		e.checkpoint(j)
	}
	return err
}

// reopen returns the unfinished file if the download can continue with it.
func reopen(d model.Download) *os.File {
	if !d.Resumable || d.Size == nil || len(d.Parts) == 0 || d.Path == "" {
		return nil
	}
	file, err := disk.Open(d.Path)
	if err != nil {
		return nil
	}
	if info, err := file.Stat(); err != nil || info.Size() != *d.Size {
		file.Close()
		return nil
	}
	return file
}

// open is called when the server has said what the file is, before any byte is kept.
func (e *Engine) open(j *job, id string, info fetch.Info) (io.WriterAt, error) {
	e.mu.Lock()
	d := e.find(id)
	if d == nil {
		e.mu.Unlock()
		return nil, errStopped
	}
	// The name is still our guess from the link, so the server knows better.
	if d.Name == disk.CleanName(model.NameFromLink(d.URL)) {
		e.rename(d, info.Name)
	}
	folder, name := d.Folder, d.Name
	e.mu.Unlock()

	if j.file == nil {
		file, err := disk.Create(folder, name)
		if err != nil {
			return nil, err
		}
		j.file = file
	}
	if err := disk.Fit(j.file, max(info.Size, 0)); err != nil {
		return nil, err
	}

	e.mu.Lock()
	d.Path, d.Resumable, d.ETag, d.LastModified = j.file.Name(), info.Resumable, info.ETag, info.LastModified
	d.Received, d.Parts, d.Size = 0, []model.Part{}, nil
	if info.Size >= 0 {
		d.Size = new(info.Size)
	}
	j.safe, j.counted = fetch.Progress{}, 0
	e.touch(d)
	e.mu.Unlock()
	return j.file, e.save(id)
}

// rename gives a download a better name, and the folder for its kind. Call it with the lock.
func (e *Engine) rename(d *model.Download, name string) {
	before := d.Kind.Folder()
	d.Name = disk.CleanName(name)
	d.Kind = d.FindKind()
	if e.settings.SortByKind && d.Kind.Folder() != before {
		if before != "" && filepath.Base(d.Folder) == before {
			d.Folder = filepath.Dir(d.Folder)
		}
		d.Folder = filepath.Join(d.Folder, d.Kind.Folder())
	}
}

// keepSaving notes the progress every few seconds.
func (e *Engine) keepSaving(ctx context.Context, j *job, id string) {
	ticker := time.NewTicker(saveEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if e.checkpoint(j) {
				if err := e.save(id); err != nil {
					log.Println("could not save the progress:", err)
				}
			}
		}
	}
}

// checkpoint first notes how far the download is and then flushes the file. The
// other way round, the note could promise bytes that are not on the disk.
func (e *Engine) checkpoint(j *job) bool {
	progress := j.transfer.Progress()
	if progress.Received == 0 {
		return false
	}
	var flush func() error
	switch {
	case j.video != nil:
		flush = j.video.Save
	case j.torrent != nil:
		flush = j.torrent.Save
	default:
		flush = j.file.Sync
	}
	if err := flush(); err != nil {
		log.Println("could not flush a file:", err)
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	j.safe = progress
	return true
}

func hostOf(link string) string {
	parsed, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}
