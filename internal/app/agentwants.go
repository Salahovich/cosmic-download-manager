package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/agent"
	"github.com/Salahovich/cosmic-download-manager/internal/engine"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/video"
)

const (
	// lookTime is how long the links of an agent are looked at, all together. The rest goes on without.
	lookTime = 25 * time.Second
	// mostLooks at the same time.
	mostLooks = 6
	// A website with videos needs seconds for each, so more than this are not looked at.
	mostPages = 5
)

// Asked is what an AI agent wants for a link. The person can change all of it.
type Asked struct {
	Agent string `json:"agent"`
	// Question tells the agent later what became of it.
	Question string `json:"question"`
	Folder   string `json:"folder,omitempty"`
	Quality  string `json:"quality,omitempty"`
	Group    string `json:"group,omitempty"`
	Checksum string `json:"checksum,omitempty"`
	Skip     []int  `json:"skip,omitempty"`
	StartAt  *int64 `json:"startAt,omitempty"`
	OneByOne bool   `json:"oneByOne,omitempty"`
}

// want is one link of an agent, after a look at it.
type want struct {
	link BrowserLink
	// refused says why the person is not even asked.
	refused string
}

// look finds out what is behind each link, so that nobody is asked about something that does not work.
func look(ctx context.Context, e *engine.Engine, wanted []agent.Wanted) []want {
	ctx, cancel := context.WithTimeout(ctx, lookTime)
	defer cancel()
	found := make([]want, len(wanted))
	pages := 0
	for _, w := range wanted {
		if video.IsPage(w.URL) {
			pages++
		}
	}
	places := make(chan struct{}, mostLooks)
	var all sync.WaitGroup
	for index, w := range wanted {
		all.Go(func() {
			places <- struct{}{}
			defer func() { <-places }()
			found[index] = lookAt(ctx, e, w, pages <= mostPages)
		})
	}
	all.Wait()
	return found
}

func lookAt(ctx context.Context, e *engine.Engine, w agent.Wanted, pages bool) want {
	link := BrowserLink{URL: strings.TrimSpace(w.URL), Name: strings.TrimSpace(w.Name), Asked: &Asked{Quality: w.Quality}}
	refuse := func(why string) want { return want{link: link, refused: why} }
	if err := e.CheckLink(link.URL); err != nil {
		return refuse(err.Error())
	}
	if w.Checksum != "" {
		if err := engine.CheckChecksum(w.Checksum); err != nil {
			return refuse(err.Error())
		}
		link.Asked.Checksum = w.Checksum
	}
	if !pages && video.IsPage(link.URL) {
		return want{link: link}
	}
	info, err := e.Inspect(ctx, link.URL)
	switch {
	case err != nil && ctx.Err() != nil:
		return want{link: link}
	case err != nil:
		return refuse(sentences(err))
	case len(info.Entries) > 0:
		return refuse(fmt.Sprintf("This is a list of %d videos. Take the ones you want from inspect_link, and download them by their own urls.", max(info.Total, len(info.Entries))))
	case info.Page && !info.Video:
		return refuse("This is a web page and not a file. Use find_files to see which files are on it.")
	}
	// A .torrent file becomes a magnet link.
	link.URL, link.Info = info.URL, &info
	if len(w.Files) == 0 {
		return want{link: link}
	}
	if !info.Torrent {
		if info.Files, err = e.LookInside(ctx, link.URL); err != nil {
			return refuse(sentences(err))
		}
	}
	if link.Asked.Skip, err = without(info.Files, w.Files); err != nil {
		return refuse(err.Error())
	}
	return want{link: link}
}

// sentences are the problem, and what can be done about it.
func sentences(err error) string {
	var failure *model.Failure
	if errors.As(err, &failure) {
		return strings.TrimSpace(failure.Message + " " + failure.Advice)
	}
	return err.Error()
}

// without returns the numbers of the files that are not wanted.
func without(files []model.TorrentFile, wanted []int) ([]int, error) {
	if len(files) == 0 {
		return nil, errors.New("Cosmic does not know yet which files are in this one. Leave files out to get all of them.")
	}
	left := map[int]bool{}
	for _, number := range wanted {
		left[number] = true
	}
	skip := []int{}
	for _, file := range files {
		if !left[file.Index] {
			skip = append(skip, file.Index)
		}
		delete(left, file.Index)
	}
	for number := range left {
		return nil, fmt.Errorf("There is no file with the number %d in this one. Use inspect_link to see them.", number)
	}
	return skip, nil
}

// checkFolder returns the folder in its short form. An agent may not name a
// place on another computer, because Windows would show it who the person is.
func checkFolder(folder string) (string, error) {
	if folder == "" {
		return "", nil
	}
	clean := filepath.Clean(folder)
	if !filepath.IsAbs(clean) || len(filepath.VolumeName(clean)) != 2 {
		return "", errors.New(`folder has to be a whole path on this computer, such as C:\Users\me\project\data.`)
	}
	return clean, nil
}

// isIn tells whether a folder is another one, or in it.
func isIn(folder, other string) bool {
	way, err := filepath.Rel(other, folder)
	return err == nil && way != ".." && !strings.HasPrefix(way, ".."+string(filepath.Separator))
}

// needsPerson tells whether somebody has to look at it, even when agents may start downloads.
func (w want) needsPerson(settings model.Settings) bool {
	asked, info := w.link.Asked, w.link.Info
	return asked.Folder != "" && !isIn(asked.Folder, settings.Folder) ||
		info != nil && info.NeedsTools ||
		(info != nil && info.Torrent || strings.HasPrefix(strings.ToLower(w.link.URL), "magnet:")) && !settings.KnowsTorrents
}

// download is what the engine gets when nobody has to be asked.
func (w want) download(by string, settings model.Settings) model.NewDownload {
	asked, info := w.link.Asked, w.link.Info
	entry := model.NewDownload{
		URL: w.link.URL, Name: w.link.Name, Folder: asked.Folder, Connections: settings.Connections, Quality: asked.Quality,
		StartAt: asked.StartAt, OneByOne: asked.OneByOne, Checksum: asked.Checksum, Skip: asked.Skip, Agent: by,
	}
	if info == nil {
		return entry
	}
	entry.Name = cmp.Or(entry.Name, info.Name)
	entry.Inside = len(asked.Skip) > 0 && !info.Torrent
	if info.Video {
		entry.Quality = cmp.Or(entry.Quality, settings.VideoQuality)
	} else {
		entry.Quality = ""
	}
	return entry
}
