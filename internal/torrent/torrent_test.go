package torrent

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/anacrolix/torrent"
)

func TestFolder(t *testing.T) {
	link := seed(t, torrentOf(t, "My: album", album, order...), joined(), 0)
	c := local(t)
	details, err := c.Look(soon(t), link)
	if err != nil {
		t.Fatal(err)
	}
	if details.Name != "My_ album" || !details.Many || len(details.Files) != 5 || details.Files[2].Path != "extra/three_.jpg" || details.Kind(nil) != "audio" {
		t.Errorf("got %+v", details)
	}
	folder := t.TempDir()
	d, path, err := c.get(soon(t), link, folder)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range details.Files {
		same(t, filepath.Join(path, file.Path), album[order[file.Index]])
	}
	if p := d.Progress(); p.Received != p.Info.Size || p.Received != 870_011 {
		t.Errorf("received %d of %d", p.Received, p.Info.Size)
	}
	if err := Clean(folder); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(folder); !errors.Is(err, os.ErrNotExist) {
		t.Error("the folder is still there")
	}
}

func TestChoosesFiles(t *testing.T) {
	link := seed(t, torrentOf(t, "album", album, order...), joined(), 0)
	c, folder := local(t), t.TempDir()
	d, path, err := c.get(soon(t), link, folder, 0, 2, 4)
	if err != nil {
		t.Fatal(err)
	}
	same(t, filepath.Join(path, "two.mp3"), album["two.mp3"])
	left, err := os.ReadDir(path)
	if err != nil || len(left) != 2 {
		t.Errorf("there are %v, %v", left, err)
	}
	if p := d.Progress(); p.Received != 500_001 || p.Info.Size != 500_001 {
		t.Errorf("received %d of %d", p.Received, p.Info.Size)
	}
	if err := d.Save(); err != nil {
		t.Error(err)
	}
	if got := c.Received(link, folder); got[1] != 500_001 || got[0] == 0 || got[0] == 300_000 {
		t.Errorf("files have %v", got)
	}

	// The person wants others after all.
	if _, path, err = c.get(soon(t), link, folder, 1); err != nil {
		t.Fatal(err)
	}
	same(t, filepath.Join(path, "one.mp3"), album["one.mp3"])
	same(t, filepath.Join(path, "extra", "three_.jpg"), album["extra/three?.jpg"])
	if _, err := os.Stat(filepath.Join(path, "two.mp3")); !errors.Is(err, os.ErrNotExist) {
		t.Error("an unwanted file is among the others")
	}
}

func TestContinues(t *testing.T) {
	film := map[string][]byte{"film.mkv": data(9, 2<<20)}
	link := seed(t, torrentOf(t, "film.mkv", film), film["film.mkv"], 700_000)
	c, folder := local(t), t.TempDir()
	ctx, stop := context.WithCancel(soon(t))
	d := c.Download(Options{Link: link, Limiter: fetch.NewLimiter(0), Named: func(Details) (string, error) { return folder, nil }})
	time.AfterFunc(1500*time.Millisecond, func() {
		if err := d.Save(); err != nil {
			t.Error(err)
		}
		stop()
	})
	if _, err := d.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	half := c.Received(link, folder)[0]
	if half == 0 || half >= 2<<20 {
		t.Fatalf("received %d", half)
	}
	if peers := d.Peers(); len(peers) != 0 {
		t.Errorf("still knows %v", peers)
	}
	again := c.Download(Options{Link: link, Limiter: fetch.NewLimiter(0), Named: func(Details) (string, error) { return folder, nil }})
	path, err := again.Run(soon(t))
	if err != nil {
		t.Fatal(err)
	}
	same(t, path, film["film.mkv"])
	if s := again.session; s != nil {
		t.Error("the session goes on")
	}
}

func TestSharesAndRemoves(t *testing.T) {
	info := torrentOf(t, "album", album, order...)
	first, link := friend(t, info, joined(), 0)
	c := local(t)
	_, path, err := c.get(soon(t), link, t.TempDir(), 0)
	if err != nil {
		t.Fatal(err)
	}
	// People tell each other about the rest, and then nobody would need this share.
	first.Close()
	ctx, stop := context.WithCancel(soon(t))
	share, ended := c.Share(link, path, []int{0}), make(chan error, 1)
	go func() { ended <- share.Run(ctx) }()
	running := func() bool {
		share.mu.Lock()
		defer share.mu.Unlock()
		return share.session != nil
	}
	for ; !running() && ctx.Err() == nil; time.Sleep(10 * time.Millisecond) {
	}

	other := local(t)
	back := magnet(info.HashInfoBytes().HexString(), c.running.LocalPort())
	_, copied, err := other.get(soon(t), back, t.TempDir(), 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	same(t, filepath.Join(copied, "zero.nfo"), album["zero.nfo"])
	if _, _, err := c.get(soon(t), link, t.TempDir()); !errors.Is(err, ErrTwice) {
		t.Errorf("got the same torrent twice: %v", err)
	}
	stop()
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if up := share.Swarm().Uploaded; up < 70_000 {
		t.Errorf("uploaded %d", up)
	}

	mine := filepath.Join(path, "mine.txt")
	if err := os.WriteFile(mine, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	details, _ := c.Known(link)
	if err := Remove(path, details); err != nil {
		t.Error(err)
	}
	left, _ := os.ReadDir(path)
	if len(left) != 1 || left[0].Name() != "mine.txt" {
		t.Errorf("left %v", left)
	}
}

func TestReadsFiles(t *testing.T) {
	c := local(t)
	var file bytes.Buffer
	info := torrentOf(t, "one.mp3", album)
	if err := info.Write(&file); err != nil {
		t.Fatal(err)
	}
	link, details, err := c.Read(file.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if hash, name, err := Parse(link); err != nil || hash != details.Hash || name != "one.mp3" || details.Many {
		t.Errorf("got %s %s %v", hash, name, err)
	}
	if known, ok := c.Known(link); !ok || known.Size(nil) != 300_000 {
		t.Errorf("knows %+v", known)
	}
	c.Forget(details.Hash)
	if _, ok := c.Known(link); ok {
		t.Error("still knows it")
	}
	for _, bad := range []string{"", "hello", "d4:infod4:name1:aee"} {
		if _, _, err := c.Read([]byte(bad)); err == nil {
			t.Errorf("took %q", bad)
		}
	}
}

func TestLinks(t *testing.T) {
	for _, bad := range []string{"", "magnet:", "magnet:?dn=a", "https://a.com/x.torrent", "magnet:?xt=urn:btih:12"} {
		if _, _, err := Parse(bad); err == nil {
			t.Errorf("took %q", bad)
		}
	}
	hash := strings.Repeat("ab", 20)
	if got, name, err := Parse("MAGNET:?xt=urn:btih:" + hash); err != nil || got != hash || name != "Torrent abababab" {
		t.Errorf("got %s %s %v", got, name, err)
	}
	c := local(t)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := c.Look(ctx, "magnet:?xt=urn:btih:"+hash); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v", err)
	}
}

func TestSameNames(t *testing.T) {
	files := map[string][]byte{"a?.txt": data(1, 10), "a*.txt": data(2, 10), "A_.txt": data(3, 10), "../../up.txt": data(4, 10)}
	info := torrentOf(t, "..", files, "a?.txt", "a*.txt", "A_.txt", "../../up.txt")
	details, err := detailsOf(info)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{details.Name}
	for _, file := range details.Files {
		got = append(got, file.Path)
	}
	if want := "download|a_.txt|a_ (1).txt|A_ (2).txt|download/download/up.txt"; strings.Join(got, "|") != want {
		t.Errorf("got %v", got)
	}
}

func TestAsksAgainWhoWasNotReady(t *testing.T) {
	info := torrentOf(t, "one.mp3", album)
	friend := local(t)
	client, err := friend.start()
	if err != nil {
		t.Fatal(err)
	}
	link := magnet(info.HashInfoBytes().HexString(), client.LocalPort())
	time.AfterFunc(time.Second, func() {
		spec, _ := torrent.TorrentSpecFromMetaInfoErr(info)
		spec.Storage = memory{album["one.mp3"]}
		_, _, _ = client.AddTorrentSpec(spec)
	})
	folder := t.TempDir()
	if _, _, err := local(t).get(soon(t), link, folder); err != nil {
		t.Fatal(err)
	}
}
