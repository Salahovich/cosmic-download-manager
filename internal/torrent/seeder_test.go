package torrent

import (
	"bytes"
	"context"
	"errors"
	"math/rand/v2"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
)

const pieceLength = 32 << 10

func data(seed byte, size int) []byte {
	bytes := make([]byte, size)
	rand.NewChaCha8([32]byte{seed}).Read(bytes)
	return bytes
}

// album has files that share pieces, a folder, an empty file and names that Windows does not allow.
var album = map[string][]byte{
	"one.mp3":          data(1, 300_000),
	"two.mp3":          data(2, 500_001),
	"extra/three?.jpg": data(3, 70_000),
	"extra/empty.txt":  {},
	"zero.nfo":         data(4, 10),
}

// torrentOf makes a torrent out of files, and a magnet link for it.
func torrentOf(t *testing.T, name string, files map[string][]byte, order ...string) *metainfo.MetaInfo {
	t.Helper()
	info := metainfo.Info{Name: name, PieceLength: pieceLength}
	var all []byte
	if len(order) == 0 {
		all = files[name]
		info.Length = int64(len(all))
	}
	for _, path := range order {
		all = append(all, files[path]...)
		info.Files = append(info.Files, metainfo.FileInfo{Path: strings.Split(path, "/"), Length: int64(len(files[path]))})
	}
	for start := 0; start < len(all); start += pieceLength {
		sum := metainfo.HashBytes(all[start:min(start+pieceLength, len(all))])
		info.Pieces = append(info.Pieces, sum[:]...)
	}
	raw, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	return &metainfo.MetaInfo{InfoBytes: raw}
}

// memory serves the bytes of a torrent.
type memory struct{ all []byte }

func (m memory) OpenTorrent(_ context.Context, info *metainfo.Info, _ metainfo.Hash) (storage.TorrentImpl, error) {
	return storage.TorrentImpl{
		Piece: func(p metainfo.Piece) storage.PieceImpl { return memoryPiece{m.all, p.Offset()} },
		Close: func() error { return nil },
	}, nil
}

type memoryPiece struct {
	all  []byte
	from int64
}

func (p memoryPiece) ReadAt(b []byte, at int64) (int, error) {
	return bytes.NewReader(p.all).ReadAt(b, p.from+at)
}

func (p memoryPiece) WriteAt([]byte, int64) (int, error) { return 0, errors.New("read only") }

func (p memoryPiece) MarkComplete() error { return nil }

func (p memoryPiece) MarkNotComplete() error { return nil }

func (p memoryPiece) Completion() storage.Completion {
	return storage.Completion{Ok: true, Complete: true}
}

// seed starts somebody else who has the torrent, and returns a magnet link that leads there.
func seed(t *testing.T, info *metainfo.MetaInfo, all []byte, speed int64) string {
	t.Helper()
	_, link := friend(t, info, all, speed)
	return link
}

// friend is a seed that can go away.
func friend(t *testing.T, info *metainfo.MetaInfo, all []byte, speed int64) (*Client, string) {
	t.Helper()
	c := NewClient(t.TempDir(), nil)
	c.Local = true
	c.LimitUpload(speed)
	client, err := c.start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	spec, err := torrent.TorrentSpecFromMetaInfoErr(info)
	if err != nil {
		t.Fatal(err)
	}
	spec.Storage = memory{all}
	if _, _, err := client.AddTorrentSpec(spec); err != nil {
		t.Fatal(err)
	}
	return c, magnet(info.HashInfoBytes().HexString(), client.LocalPort())
}

func magnet(hash string, port int) string {
	return "magnet:?xt=urn:btih:" + hash + "&dn=" + url.QueryEscape("From a friend") + "&x.pe=127.0.0.1:" + strconv.Itoa(port)
}

func local(t *testing.T) *Client {
	t.Helper()
	c := NewClient(filepath.Join(t.TempDir(), "torrents"), nil)
	c.Local = true
	t.Cleanup(c.Close)
	return c
}

func soon(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func (c *Client) get(ctx context.Context, link, folder string, skip ...int) (*Download, string, error) {
	d := c.Download(Options{Link: link, Skip: skip, Limiter: fetch.NewLimiter(0), Named: func(Details) (string, error) { return folder, nil }})
	path, err := d.Run(ctx)
	return d, path, err
}

func same(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Error(err)
	} else if !bytes.Equal(got, want) {
		t.Errorf("%s has other bytes", path)
	}
}

var order = []string{"one.mp3", "two.mp3", "extra/three?.jpg", "extra/empty.txt", "zero.nfo"}

func joined() []byte {
	var all []byte
	for _, name := range order {
		all = append(all, album[name]...)
	}
	return all
}
