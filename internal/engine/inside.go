package engine

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/archive"
	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

const (
	// A slow server, or a RAR file with many files, can take a while.
	lookInsideTime = 2 * time.Minute
	// mostLooked is how many archives to remember for the moment between looking and adding.
	mostLooked = 50
)

// looked is what an archive on a server has in it.
type looked struct {
	*archive.Listing
	info fetch.Info
}

// LookInside reads which files a ZIP, 7z, RAR or ISO file has, without downloading it.
func (e *Engine) LookInside(ctx context.Context, link string) ([]model.TorrentFile, error) {
	if err := checkLink(link); err != nil {
		return nil, err
	}
	asked := ctx
	ctx, cancel := context.WithTimeout(ctx, lookInsideTime)
	defer cancel()
	client := e.client.As(e.accessTo(link))
	info, err := client.Inspect(ctx, link)
	if err != nil {
		return nil, explain(err, link, 1)
	}
	format := archive.FormatOf(info.Name)
	if !info.Resumable {
		return nil, &model.Failure{Message: "This server only sends the whole " + archive.NameOf(format) + " file.", Advice: "Download all of it."}
	}
	listing, err := archive.Look(format, client.NewReader(ctx, link, info), info.Size)
	switch {
	case asked.Err() != nil:
		return nil, asked.Err()
	case err != nil && ctx.Err() != nil:
		return nil, &model.Failure{Message: "It takes too long to look inside this " + archive.NameOf(format) + " file.", Advice: "Download all of it."}
	case err != nil && fetch.IsAnswer(err):
		return nil, explain(err, link, 1)
	case err != nil:
		return nil, &model.Failure{Message: "Cosmic cannot choose from this " + archive.NameOf(format) + " file: " + reason(err) + ".", Advice: "Download all of it."}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.looked) >= mostLooked {
		clear(e.looked)
	}
	e.looked[link] = looked{listing, info}
	return listing.Files, nil
}

// addInside makes a download out of the chosen files of an archive.
func (e *Engine) addInside(entry model.NewDownload, name string) (*model.Download, error) {
	e.mu.Lock()
	found, ok := e.looked[entry.URL]
	e.mu.Unlock()
	if !ok {
		return nil, errors.New("Look inside the file once more, then choose from it.")
	}
	ownName := archive.FormatOf(name) != ""
	if ownName {
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	inside, err := found.Plan(entry.Skip, name)
	if err != nil {
		return nil, errors.New("Choose at least one of the files.")
	}
	if single := inside.Plan.Paths[0]; !inside.Many && ownName {
		name = single
	} else if !inside.Many && filepath.Ext(name) == "" {
		name += filepath.Ext(single)
	}
	d := &model.Download{
		Name: disk.CleanName(name), Inside: inside, Size: new(archive.Size(inside.Plan)), Access: e.accessTo(entry.URL),
		ETag: found.info.ETag, LastModified: found.info.LastModified,
	}
	d.Kind = d.FindKind()
	return d, nil
}

// downloadInside does the same as download for some files of an archive.
func (e *Engine) downloadInside(ctx context.Context, j *job, d model.Download) (string, error) {
	plan := d.Inside.Plan
	parts := d.Parts
	if j.file = reopen(d); j.file == nil {
		parts = nil
		if d.Path != "" {
			removeUnfinished(d.Path)
		}
		if err := e.openInside(j, d); err != nil {
			return "", &fetch.WriteError{Err: err}
		}
	}
	e.mu.Lock()
	now := e.find(d.ID)
	if now == nil {
		e.mu.Unlock()
		return "", errStopped
	}
	run := archive.NewDownload(e.client.As(d.Access), fetch.Options{
		URL: d.URL, Tries: e.settings.Tries, Connections: e.connections(now), Limiter: e.limiter(now),
		Info: fetch.Info{ETag: d.ETag, LastModified: d.LastModified},
		// It would start again with the whole file.
		Open: func(fetch.Info) (io.WriterAt, error) {
			return nil, &model.Failure{Message: "The " + archive.NameOf(d.Inside.Format) + " file on " + hostOf(d.URL) + " is another one now.", Advice: "Remove this download, then look inside the new one."}
		},
	}, plan, j.file, parts)
	j.transfer = run
	e.mu.Unlock()

	if err := e.whileSaving(ctx, j, d.ID, func() error { return run.Run(ctx) }); err != nil {
		return "", err
	}
	// From here on nothing is lost when it breaks off: only the unpacking starts again.
	if e.checkpoint(j) {
		if err := e.save(d.ID); err != nil {
			return "", err
		}
	}
	return e.unpack(ctx, j, d)
}

// openInside makes the unfinished file, if there is room for it and for what comes out of it.
func (e *Engine) openInside(j *job, d model.Download) error {
	file, err := disk.Create(d.Folder, d.Name)
	if err != nil {
		return err
	}
	j.file = file
	if err := disk.Room(d.Folder, *d.Size+d.Inside.Plan.Unpacked); err != nil {
		return err
	}
	if err := disk.Fit(file, *d.Size); err != nil {
		return err
	}
	e.mu.Lock()
	if now := e.find(d.ID); now != nil {
		now.Path, now.Resumable, now.Received, now.Parts = file.Name(), true, 0, []model.Part{}
		j.safe, j.counted = fetch.Progress{}, 0
		e.touch(now)
	}
	e.mu.Unlock()
	return e.save(d.ID)
}

// unpack ends with the chosen files in their place, and without the packed ones.
func (e *Engine) unpack(ctx context.Context, j *job, d model.Download) (string, error) {
	plan, unfinished := d.Inside.Plan, j.file.Name()
	folder := archive.Folder(unfinished)
	e.mu.Lock()
	if now := e.find(d.ID); now != nil {
		now.Step = model.Unpacking
		e.touch(now)
	}
	e.mu.Unlock()

	// One that broke off may have left something.
	if err := os.RemoveAll(folder); err != nil {
		return "", &fetch.WriteError{Err: err}
	}
	defer os.RemoveAll(folder)
	if err := disk.Room(filepath.Dir(folder), plan.Unpacked); err != nil {
		return "", err
	}
	if err := archive.Unpack(ctx, j.file, d.Inside, folder); err != nil {
		if archive.Broken(err) {
			e.mu.Lock()
			j.startOver = true
			e.mu.Unlock()
			return "", &model.Failure{Message: "The files came broken out of the " + archive.NameOf(d.Inside.Format) + " file.", Advice: "Try again. If that does not help, the file on the website is damaged."}
		}
		return "", err
	}
	result := folder
	if !d.Inside.Many {
		result = filepath.Join(folder, plan.Paths[0])
	}
	placed, err := e.place(d.ID, result)
	if err != nil {
		return "", err
	}
	j.file.Close()
	j.file = nil
	removeUnfinished(unfinished)
	return placed, nil
}
