package engine

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
)

// friend is somebody else who has a folder with three files, and shares it.
type friend struct {
	*torrent.Client
	link string
	// file is the content of a .torrent file.
	file  []byte
	share *torrent.Share
	stop  func()
}

var trip = []struct {
	name string
	data []byte
}{
	{"film.mp4", content(20, 2*megabyte).data},
	{"photo.jpg", content(21, 300_000).data},
	{"notes/read me.txt", content(22, 5_000).data},
}

func newFriend(t *testing.T, speed int64) *friend {
	t.Helper()
	folder := filepath.Join(t.TempDir(), "Trip")
	info := metainfo.Info{Name: "Trip", PieceLength: 32 << 10}
	var all []byte
	for _, file := range trip {
		path := filepath.Join(folder, file.name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, file.data, 0o644); err != nil {
			t.Fatal(err)
		}
		all = append(all, file.data...)
		info.Files = append(info.Files, metainfo.FileInfo{Path: strings.Split(file.name, "/"), Length: int64(len(file.data))})
	}
	for start := 0; start < len(all); start += int(info.PieceLength) {
		sum := metainfo.HashBytes(all[start:min(start+int(info.PieceLength), len(all))])
		info.Pieces = append(info.Pieces, sum[:]...)
	}
	raw, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	var file bytes.Buffer
	if err := (&metainfo.MetaInfo{InfoBytes: raw}).Write(&file); err != nil {
		t.Fatal(err)
	}

	f := &friend{Client: torrent.NewClient(t.TempDir(), nil), file: file.Bytes()}
	f.Local = true
	f.LimitUpload(speed)
	link, _, err := f.Read(f.file)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	ended := make(chan struct{})
	f.share = f.Share(link, folder, nil)
	go func() {
		defer close(ended)
		_ = f.share.Run(ctx)
	}()
	for f.Port() == 0 {
		time.Sleep(time.Millisecond)
	}
	f.link = link + "&x.pe=127.0.0.1:" + strconv.Itoa(f.Port())
	f.stop = func() {
		stop()
		<-ended
		f.Close()
	}
	t.Cleanup(f.stop)
	return f
}

func (f *fixture) addTorrent(entry model.NewDownload) string {
	f.t.Helper()
	id, err := f.AddOne(entry)
	f.check(err)
	return id
}

// hasTrip compares the files with these numbers.
func (f *fixture) hasTrip(folder string, numbers ...int) {
	f.t.Helper()
	for number, file := range trip {
		got, err := os.ReadFile(filepath.Join(folder, file.name))
		if wanted := slices.Contains(numbers, number); wanted && !bytes.Equal(got, file.data) {
			f.t.Errorf("%s is wrong: %v", file.name, err)
		} else if !wanted && err == nil {
			f.t.Errorf("%s was not wanted", file.name)
		}
	}
}

func TestTorrent(t *testing.T) {
	other := newFriend(t, 0)
	f := setup(t, nil)
	info, err := f.Inspect(context.Background(), other.link)
	f.check(err)
	if !info.Torrent || info.Name != "Trip" || len(info.Files) != 3 || info.Kind != model.Video || *info.Size != 2*megabyte+305_000 {
		t.Errorf("got %+v", info)
	}
	f.set(`{"share": "always"}`)
	id := f.addTorrent(model.NewDownload{URL: other.link, Skip: []int{1}, Checksum: "nothing"})
	f.is(id, model.Finished)
	d := f.get(id)
	if d.Path != filepath.Join(f.folder, "Trip") || d.Received != 2*megabyte+5_000 || *d.Size != d.Received || !d.Torrent.Sharing || d.Kind != model.Video {
		t.Errorf("got %+v, %+v", d, d.Torrent)
	}
	f.hasTrip(d.Path, 0, 2)
	if got := f.files(); len(got) != 1 {
		t.Errorf("the folder has %v", got)
	}
	if swarm, err := f.Swarm(id); err != nil || len(swarm.Files) != 3 || swarm.Files[0].Received != 2*megabyte || swarm.Files[1].Received != 0 {
		t.Errorf("got %+v, %v", swarm, err)
	}

	// It moves while it is shared, and goes on after a restart.
	f.check(f.Edit([]string{id}, Changes{Name: new("Holiday")}))
	f.until("it is shared again", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.shares[id] != nil })
	f.hasTrip(filepath.Join(f.folder, "Holiday"), 0, 2)
	f.check(f.Close())
	f.open()
	if d := f.get(id); !d.Torrent.Sharing || d.Kind != model.Video || !slices.Equal(d.Torrent.Skip, []int{1}) {
		t.Errorf("after a restart it is %+v", d.Torrent)
	}

	// Others get from here what they need.
	f.until("it listens", func() bool { return f.torrents.Port() != 0 })
	third := torrent.NewClient(t.TempDir(), nil)
	third.Local = true
	defer third.Close()
	folder := t.TempDir()
	back := strings.Split(other.link, "&x.pe")[0] + "&x.pe=127.0.0.1:" + strconv.Itoa(f.torrents.Port())
	_, err = third.Download(torrent.Options{
		Link: back, Skip: []int{1, 2}, Limiter: fetch.NewLimiter(0),
		Named: func(torrent.Details) (string, error) { return folder, nil },
	}).Run(context.Background())
	f.check(err)
	f.until("the uploads are counted", func() bool { return f.get(id).Torrent.Uploaded > 0 })

	f.check(f.Share([]string{id}, false))
	f.until("it is no longer shared", func() bool { return !f.get(id).Torrent.Sharing })
	f.check(f.Share([]string{id}, true))
	f.until("it is shared again", func() bool { return f.get(id).Torrent.Sharing })
	f.check(f.Remove([]string{id}, true))
	if got := f.files(); len(got) != 0 {
		t.Errorf("left %v", got)
	}
	if left, _ := os.ReadDir(filepath.Join(filepath.Dir(f.database()), "torrents")); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

func TestTorrentChangesItsMind(t *testing.T) {
	other := newFriend(t, 700_000)
	f := setup(t, nil)
	f.set(`{"share": "never"}`)
	id := f.addTorrent(model.NewDownload{URL: other.link})
	f.partly(id)
	if d := f.get(id); d.Name != "Trip" || d.Torrent.Files != 3 {
		t.Errorf("got %+v", d)
	}
	if _, err := f.AddOne(model.NewDownload{URL: other.link}); err == nil {
		t.Error("the same torrent is there twice")
	}
	f.until("much arrived", func() bool { return f.get(id).Received > 600_000 })
	f.check(f.Pause([]string{id}))
	f.until("it stopped", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.jobs[id] == nil })
	half := f.get(id).Received
	f.check(f.Close())
	f.open()
	if d := f.get(id); d.Status != model.Paused || d.Received != half {
		t.Errorf("after a restart it has %d of %d", d.Received, half)
	}
	if err := f.Edit([]string{id}, Changes{Skip: &[]int{0, 1, 2}}); err == nil {
		t.Error("a torrent without files")
	}
	f.check(f.Edit([]string{id}, Changes{Skip: &[]int{0}}))
	if d := f.get(id); *d.Size != 305_000 || d.Received > 305_000 {
		t.Errorf("it is %d of %d", d.Received, *d.Size)
	}
	f.check(f.Resume([]string{id}))
	f.is(id, model.Finished)
	f.hasTrip(filepath.Join(f.folder, "Trip"), 1, 2)
	if d := f.get(id); d.Torrent.Sharing || d.Received != 305_000 {
		t.Errorf("got %+v", d.Torrent)
	}
	if got := f.files(); len(got) != 1 {
		t.Errorf("the folder has %v", got)
	}
}

func TestTorrentRemovedHalfway(t *testing.T) {
	other := newFriend(t, 500_000)
	f := setup(t, nil)
	id := f.addTorrent(model.NewDownload{URL: other.link})
	f.partly(id)
	f.check(f.Remove([]string{id}, false))
	if got := f.files(); len(got) != 0 {
		t.Errorf("left %v", got)
	}
}

func TestTorrentGivesBackAndEnds(t *testing.T) {
	other := newFriend(t, 0)
	f := setup(t, nil)
	id := f.addTorrent(model.NewDownload{URL: other.link})
	f.is(id, model.Finished)
	other.stop()
	if d := f.get(id); !d.Torrent.Sharing || d.Torrent.Goal != 2*megabyte+305_000 {
		t.Errorf("got %+v", d.Torrent)
	}
	third := torrent.NewClient(t.TempDir(), nil)
	third.Local = true
	defer third.Close()
	folder := t.TempDir()
	back := strings.Split(other.link, "&x.pe")[0] + "&x.pe=127.0.0.1:" + strconv.Itoa(f.torrents.Port())
	ctx, stop := context.WithCancel(context.Background())
	var getting sync.WaitGroup
	getting.Go(func() {
		// It may miss the end, because giving stops as soon as enough was sent.
		_, _ = third.Download(torrent.Options{
			Link: back, Limiter: fetch.NewLimiter(0),
			Named: func(torrent.Details) (string, error) { return folder, nil },
		}).Run(ctx)
	})
	f.until("it gave enough", func() bool { return !f.get(id).Torrent.Sharing })
	stop()
	getting.Wait()
	if d := f.get(id); d.Torrent.Uploaded < 2*megabyte+305_000 {
		t.Errorf("gave %d", d.Torrent.Uploaded)
	}
}

func TestTorrentFromAWebsite(t *testing.T) {
	other := newFriend(t, 0)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/broken.torrent" {
			_, _ = w.Write([]byte("no torrent"))
			return
		}
		w.Header().Set("Content-Type", "application/x-bittorrent")
		_, _ = w.Write(other.file)
	}))
	defer server.Close()
	f := setup(t, nil)
	info, err := f.Inspect(context.Background(), server.URL+"/get?id=7")
	f.check(err)
	if !info.Torrent || !torrent.IsLink(info.URL) || len(info.Files) != 3 {
		t.Errorf("got %+v", info)
	}
	source := info.Source
	if source == nil || source.URL != server.URL+"/get?id=7" || source.Torrent || filepath.Ext(source.Name) != ".torrent" || *source.Size != int64(len(other.file)) {
		t.Fatalf("got the source %+v", source)
	}
	// Somebody can want the .torrent file itself.
	id, err := f.AddOne(model.NewDownload{URL: source.URL, Name: source.Name})
	f.check(err)
	f.is(id, model.Finished)
	d := f.get(id)
	if content, err := os.ReadFile(filepath.Join(d.Folder, d.Name)); err != nil || d.Torrent != nil || !bytes.Equal(content, other.file) {
		t.Errorf("saved %d bytes as %+v, %v", len(content), d, err)
	}
	found, err := f.Fits(context.Background(), server.URL+"/trip.torrent", "application/x-bittorrent", 0, 50*megabyte)
	f.check(err)
	if !found.Torrent || found.Source == nil || found.Source.Name != "trip.torrent" {
		t.Errorf("got %+v", found)
	}
	if info, err := f.Inspect(context.Background(), server.URL+"/broken.torrent"); err != nil || info.Torrent {
		t.Errorf("got %+v, %v", info, err)
	}
	if _, err := f.ReadTorrent([]byte("no torrent")); err == nil {
		t.Error("read something else")
	}
}

func TestTorrentNobodyHas(t *testing.T) {
	lookTime = 200 * time.Millisecond
	defer func() { lookTime = 45 * time.Second }()
	f := setup(t, nil)
	link := "magnet:?xt=urn:btih:" + strings.Repeat("ab", 20) + "&dn=Rare+film"
	info, err := f.Inspect(context.Background(), link)
	f.check(err)
	if !info.Torrent || info.Name != "Rare film" || len(info.Files) != 0 {
		t.Errorf("got %+v", info)
	}
	id := f.addTorrent(model.NewDownload{URL: link})
	f.until("it looks for others", func() bool { return f.get(id).Step == model.Looking })
	f.check(f.Pause([]string{id}))
	f.check(f.Remove([]string{id}, false))
	if _, err := f.Inspect(context.Background(), "magnet:?dn=nothing"); err == nil {
		t.Error("took half a link")
	}
}
