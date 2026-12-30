package engine

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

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
