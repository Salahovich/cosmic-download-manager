package fetch

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func parse(t *testing.T, text string) ([]Piece, error) {
	t.Helper()
	base, _ := url.Parse("https://a.com/x/list.m3u8?token=1")
	return pieces([]byte(text), base, func(link string) ([]byte, error) {
		if link != "https://a.com/x/key" {
			t.Errorf("asked for the key at %s", link)
		}
		return []byte("0123456789abcdef"), nil
	})
}

func TestPlaylist(t *testing.T) {
	list, err := parse(t, "#EXTM3U\r\n#EXT-X-MEDIA-SEQUENCE:7\r\n#EXT-X-MAP:URI=\"init.mp4\",BYTERANGE=\"100@0\"\r\n"+
		"#EXTINF:4.5,title\r\none.m4s?a=1\r\n#EXT-X-BYTERANGE:50@10\r\n#EXTINF:3,\r\n/two.m4s\r\n#EXT-X-BYTERANGE:20\r\n/two.m4s\r\n"+
		"#EXT-X-KEY:METHOD=AES-128,URI=\"key\"\r\nthree.ts\r\n#EXT-X-KEY:METHOD=AES-128,URI=\"key\",IV=0xFF\r\nhttps://b.com/four.ts\r\n"+
		"#EXT-X-KEY:METHOD=NONE\r\nfive.ts\r\n#EXT-X-ENDLIST\r\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"https://a.com/x/init.mp4 0 100 0 false 0", "https://a.com/x/one.m4s?a=1 0 0 4.5 false 0",
		"https://a.com/two.m4s 10 50 3 false 0", "https://a.com/two.m4s 60 20 0 false 0",
		"https://a.com/x/three.ts 0 0 0 true 10", "https://b.com/four.ts 0 0 0 true 255", "https://a.com/x/five.ts 0 0 0 false 0",
	}
	for index, one := range list {
		last := byte(0)
		if one.IV != nil {
			last = one.IV[15]
		}
		if got := strings.TrimSpace(fmt.Sprintln(one.URL, one.Start, one.Length, one.Seconds, one.Key != nil, last)); index >= len(want) || got != want[index] {
			t.Errorf("piece %d: %s", index, got)
		}
	}
	if len(list) != len(want) {
		t.Errorf("%d pieces", len(list))
	}
}

func TestPlaylistsThatCannotWork(t *testing.T) {
	for text, want := range map[string]error{
		"#EXTM3U\n#EXTINF:4,\na.ts\n": ErrLive,
		"#EXTM3U\n#EXT-X-KEY:METHOD=SAMPLE-AES,URI=\"skd://x\"\na.ts\n#EXT-X-ENDLIST":              ErrProtected,
		"#EXTM3U\n#EXT-X-KEY:METHOD=AES-128,KEYFORMAT=\"com.x\",URI=\"key\"\na.ts\n#EXT-X-ENDLIST": ErrProtected,
		"#EXTM3U\nhttp://a.com/a.ts\n#EXT-X-ENDLIST":                                               ErrInsecure,
		"#EXTM3U\nfile:///C:/Windows/win.ini\n#EXT-X-ENDLIST":                                      nil,
		"#EXTM3U\n#EXT-X-BYTERANGE:-5@1\na.ts\n#EXT-X-ENDLIST":                                     nil,
		"#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1\nlow.m3u8":                                         nil,
		"#EXTM3U\n#EXT-X-ENDLIST":                                                                  nil,
		"<html>":                                                                                   nil,
	} {
		if _, err := parse(t, text); err == nil || want != nil && !errors.Is(err, want) {
			t.Errorf("%q gave %v", text, err)
		}
	}
}

// stream serves a playlist of pieces, some of them locked, and breaks some answers.
type stream struct {
	*httptest.Server
	pieces   [][]byte
	key      []byte
	broken   sync.Map
	requests atomic.Int32
	atOnce   atomic.Int32
	most     atomic.Int32
	delay    time.Duration
}

func newStream(t *testing.T, count, size int) *stream {
	s := &stream{key: []byte("0123456789abcdef")}
	for index := range count {
		s.pieces = append(s.pieces, content(byte(index), size+index))
	}
	s.Server = httptest.NewServer(s)
	t.Cleanup(s.Close)
	return s
}

func (s *stream) whole() []byte { return bytes.Join(s.pieces, nil) }

func (s *stream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/list":
		text := "#EXTM3U\n"
		for index := range s.pieces {
			if index == len(s.pieces)/2 {
				text += "#EXT-X-KEY:METHOD=AES-128,URI=\"key\"\n"
			}
			text += fmt.Sprintf("#EXTINF:2,\n%d.ts\n", index)
		}
		fmt.Fprint(w, text+"#EXT-X-ENDLIST\n")
		return
	case "/key":
		w.Write(s.key)
		return
	}
	s.requests.Add(1)
	now := s.atOnce.Add(1)
	defer s.atOnce.Add(-1)
	for most := s.most.Load(); now > most && !s.most.CompareAndSwap(most, now); most = s.most.Load() {
	}
	time.Sleep(s.delay)
	var index int
	fmt.Sscanf(r.URL.Path, "/%d.ts", &index)
	if r.Header.Get("Referer") != "https://a.com" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	data := s.pieces[index]
	if index >= len(s.pieces)/2 {
		padding := aes.BlockSize - len(data)%aes.BlockSize
		data = append(bytes.Clone(data), bytes.Repeat([]byte{byte(padding)}, padding)...)
		iv := make([]byte, 16)
		iv[15] = byte(index)
		block, _ := aes.NewCipher(s.key)
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(data, data)
	}
	w.Header().Set("Content-Length", fmt.Sprint(len(data)))
	if _, before := s.broken.LoadOrStore(index, true); index%5 == 3 && !before {
		w.Write(data[:len(data)/2])
		panic(http.ErrAbortHandler)
	}
	w.Write(data)
}

func (s *stream) start(t *testing.T, path string, done int, size int64, connections int, limiter *Limiter) (*Pieces, *os.File) {
	t.Helper()
	client := NewClient()
	header := http.Header{"Referer": {"https://a.com"}}
	list, err := client.Playlist(t.Context(), s.URL+"/list", header)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	p := NewPieces(client, PiecesOptions{
		Pieces: list, Header: header, File: file, Done: done, Bytes: size, Connections: connections, Tries: 3, Limiter: limiter,
	})
	p.backoff = func(int) time.Duration { return time.Millisecond }
	return p, file
}

func TestPiecesArriveInOrder(t *testing.T) {
	t.Parallel()
	for _, connections := range []int{1, 0, 20} {
		s := newStream(t, 40, 70_000)
		s.delay = 5 * time.Millisecond
		path := filepath.Join(t.TempDir(), "v")
		p, _ := s.start(t, path, 0, 0, connections, NewLimiter(0))
		if err := p.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile(path)
		if !bytes.Equal(got, s.whole()) {
			t.Error("wrong bytes")
		}
		want := connections
		if want == 0 {
			want = automaticPieces
		}
		if most := int(s.most.Load()); most > want || want > 1 && most < 3 {
			t.Errorf("%d connections, wanted %d", most, want)
		}
		if progress := p.Progress(); progress.Info.Size != int64(len(got)) || progress.Received != int64(len(got)) {
			t.Errorf("%+v", progress)
		}
	}
}

func TestPiecesContinueAfterAPause(t *testing.T) {
	t.Parallel()
	s := newStream(t, 30, 50_000)
	s.delay = 20 * time.Millisecond
	path := filepath.Join(t.TempDir(), "v")
	p, file := s.start(t, path, 0, 0, 3, NewLimiter(0))
	stopped := errors.New("stopped")
	ctx, cancel := context.WithCancelCause(t.Context())
	go func() {
		for done, _ := p.Written(); done < 9; done, _ = p.Written() {
			time.Sleep(time.Millisecond)
		}
		progress := p.Progress()
		if size := progress.Info.Size; size < int64(len(s.whole()))*9/10 || size > int64(len(s.whole()))*11/10 {
			t.Errorf("guessed %d of %d", size, len(s.whole()))
		}
		cancel(stopped)
	}()
	if err := p.Run(ctx); !errors.Is(err, stopped) {
		t.Fatal(err)
	}
	done, size := p.Written()
	file.Close()
	before := s.requests.Load()
	p, _ = s.start(t, path, done, size, 3, NewLimiter(0))
	if err := p.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, s.whole()) {
		t.Error("wrong bytes")
	}
	if again := s.requests.Load() - before; int(again) > 30-done+5 {
		t.Errorf("%d requests for %d pieces", again, 30-done)
	}
}

func TestPiecesObeyTheLimit(t *testing.T) {
	t.Parallel()
	s := newStream(t, 20, 50_000)
	p, _ := s.start(t, filepath.Join(t.TempDir(), "v"), 0, 0, 8, NewLimiter(500_000))
	started := time.Now()
	if err := p.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(started); took < 1700*time.Millisecond || took > 3*time.Second {
		t.Errorf("1 MB at 0.5 MB/s took %s", took)
	}
}

func TestPiecesGiveUp(t *testing.T) {
	t.Parallel()
	s := newStream(t, 5, 1000)
	p, _ := s.start(t, filepath.Join(t.TempDir(), "v"), 0, 0, 0, NewLimiter(0))
	p.options.Header = nil
	var status *StatusError
	if err := p.Run(t.Context()); !errors.As(err, &status) || status.Code != http.StatusForbidden {
		t.Errorf("gave %v", err)
	}
}

// Some video servers send large ranges slowly, so only small ones are asked for.
func TestLargestRange(t *testing.T) {
	t.Parallel()
	data := content(1, 9*megabyte+123)
	var most atomic.Int64
	r, _ := start(t, func(w http.ResponseWriter, r *http.Request) {
		var from, to int64
		if _, err := fmt.Sscanf(strings.TrimPrefix(r.Header.Get("Range"), "bytes="), "%d-%d", &from, &to); err != nil || to-from >= megabyte {
			t.Errorf("asked for %q", r.Header.Get("Range"))
		}
		if r.Header.Get("Cookie") != "a=b" {
			t.Error("the cookie is missing")
		}
		most.Store(max(most.Load(), to-from+1))
		file(w, r, data)
	}, func(o *Options) { o.Most, o.Header = megabyte, http.Header{"Cookie": {"a=b"}} })
	if err := r.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(r.path); !bytes.Equal(got, data) {
		t.Error("wrong bytes")
	}
	if most.Load() != megabyte {
		t.Errorf("the largest range was %d", most.Load())
	}
}
