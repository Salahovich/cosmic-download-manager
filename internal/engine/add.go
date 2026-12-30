package engine

import (
	"cmp"
	"errors"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/torrent"
	"github.com/Salahovich/cosmic-download-manager/internal/video"
)

// Add puts downloads at the end of the queue. With a name for a group, they are kept together.
func (e *Engine) Add(entries []model.NewDownload, group string) error {
	_, err := e.AddAll(entries, group)
	return err
}

// AddAll is Add, and returns the ids in the same order.
func (e *Engine) AddAll(entries []model.NewDownload, group string) ([]string, error) {
	added, err := e.add(entries, group)
	ids := make([]string, len(added))
	for index, d := range added {
		ids[index] = d.ID
	}
	return ids, err
}

// AddOne returns the id of the new download.
func (e *Engine) AddOne(entry model.NewDownload) (string, error) {
	added, err := e.add([]model.NewDownload{entry}, "")
	if err != nil {
		return "", err
	}
	return added[0].ID, nil
}

// Download returns one of the list.
func (e *Engine) Download(id string) (model.Download, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if d := e.find(id); d != nil {
		return *d, true
	}
	return model.Download{}, false
}

func (e *Engine) add(entries []model.NewDownload, group string) ([]*model.Download, error) {
	e.mu.Lock()
	settings := e.settings
	e.mu.Unlock()
	now := time.Now().UnixMilli()
	added := []*model.Download{}
	for index, entry := range entries {
		if torrent.IsLink(entry.URL) {
			d, err := e.addTorrent(entry)
			if err != nil {
				return nil, err
			}
			if name := strings.TrimSpace(entry.Name); name != "" {
				d.Name = disk.CleanName(name)
			}
			d.Kind = d.FindKind()
			added = append(added, e.fill(d, entry, settings, now+int64(index)))
			continue
		}
		if err := checkLink(entry.URL); err != nil {
			return nil, err
		}
		checksum, err := takeChecksum(entry.Checksum)
		if err != nil {
			return nil, err
		}
		name := cmp.Or(strings.TrimSpace(entry.Name), model.NameFromLink(entry.URL))
		quality := entry.Quality
		if quality == "" && video.IsPage(entry.URL) {
			quality = settings.VideoQuality
		}
		if quality != "" {
			quality = video.CleanQuality(quality)
			name = videoName(name, quality)
		}
		name = disk.CleanName(name)
		if entry.Inside && len(entry.Skip) > 0 {
			d, err := e.addInside(entry, name)
			if err != nil {
				return nil, err
			}
			added = append(added, e.fill(d, entry, settings, now+int64(index)))
			continue
		}
		d := &model.Download{Name: name, Kind: model.KindOf(name), Quality: quality, Access: e.accessTo(entry.URL), Checksum: checksum}
		added = append(added, e.fill(d, entry, settings, now+int64(index)))
	}
	var together *model.Group
	if group = strings.TrimSpace(group); group != "" && len(added) > 1 {
		together = newGroup(group)
		for _, d := range added {
			d.Group = together.ID
		}
	}
	if err := e.store.Add(added); err != nil {
		return nil, err
	}
	e.mu.Lock()
	e.list = append(e.list, added...)
	for _, d := range added {
		e.touch(d)
	}
	if together != nil {
		e.groups, e.news.groups = append(e.groups, together), true
	}
	e.schedule()
	e.mu.Unlock()
	if together == nil {
		return added, nil
	}
	return added, e.saveGroups()
}

// fill adds what the person chose, and what is the same for every new download.
func (e *Engine) fill(d *model.Download, entry model.NewDownload, settings model.Settings, addedAt int64) *model.Download {
	d.URL, d.Folder, d.Status, d.Parts = entry.URL, cmp.Or(entry.Folder, settings.Folder), model.Queued, []model.Part{}
	d.Connections, d.SpeedLimit = clampConnections(entry.Connections), entry.SpeedLimit
	d.StartAt, d.OneByOne, d.Resumable, d.AddedAt, d.Agent = entry.StartAt, entry.OneByOne, true, addedAt, entry.Agent
	if settings.SortByKind {
		d.Folder = filepath.Join(d.Folder, d.Kind.Folder())
	}
	return d
}

func checkLink(link string) error {
	parsed, err := url.Parse(link)
	if err != nil || parsed.Host == "" || parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("Cosmic can only download links that start with http:// or https://.")
	}
	return nil
}

func clampConnections(count int) int { return min(max(count, 0), fetch.MaxConnections) }
