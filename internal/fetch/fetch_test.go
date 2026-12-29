package fetch

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const megabyte = 1 << 20

func content(seed byte, size int) []byte {
	data := make([]byte, size)
	rand.NewChaCha8([32]byte{seed}).Read(data)
	return data
}

// file serves data the way a good server does.
func file(w http.ResponseWriter, r *http.Request, data []byte) {
	w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sha256.Sum256(data)))
	http.ServeContent(w, r, "file.bin", time.Time{}, bytes.NewReader(data))
}

// slowly sends at most this many bytes a second on each connection.
type slowly struct {
	http.ResponseWriter
	speed int
}

func (s slowly) Write(data []byte) (int, error) {
	sent := 0
	for chunk := s.speed / 50; len(data) > 0; {
		n, err := s.ResponseWriter.Write(data[:min(chunk, len(data))])
		sent += n
		if err != nil {
			return sent, err
		}
		s.ResponseWriter.(http.Flusher).Flush()
		data = data[n:]
		time.Sleep(time.Second / 50)
	}
	return sent, nil
}

// cutting breaks the connection after some bytes.
type cutting struct {
	http.ResponseWriter
	left int
}

func (c *cutting) Write(data []byte) (int, error) {
	if len(data) >= c.left {
		c.ResponseWriter.Write(data[:c.left])
		c.ResponseWriter.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}
	c.left -= len(data)
	return c.ResponseWriter.Write(data)
}

type run struct {
	*Transfer
	path  string
	opens atomic.Int32
}

func start(t *testing.T, handler http.HandlerFunc, change func(*Options)) (*run, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	file, err := os.Create(t.TempDir() + "/file")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	r := &run{path: file.Name()}
	options := Options{URL: server.URL + "/file.bin", Tries: 5, Limiter: NewLimiter(0), Open: func(info Info) (io.WriterAt, error) {
		r.opens.Add(1)
		if err := file.Truncate(0); err != nil {
			return nil, err
		}
		return file, file.Truncate(max(0, info.Size))
	}}
	if change != nil {
		change(&options)
	}
	if options.Parts != nil {
		options.File = file
	}
	client := NewClient()
	client.stall = 300 * time.Millisecond
	r.Transfer = NewTransfer(client, options)
	r.backoff = func(int) time.Duration { return time.Millisecond }
	t.Cleanup(client.http.CloseIdleConnections)
	return r, server
}

func (r *run) expect(t *testing.T, data []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := r.Run(ctx); err != nil {
		t.Fatalf("download failed: %v", err)
	}
	r.compare(t, data)
}

func (r *run) compare(t *testing.T, data []byte) {
	t.Helper()
	got, err := os.ReadFile(r.path)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(got) != sha256.Sum256(data) {
		t.Fatalf("wrong bytes: got %d, want %d", len(got), len(data))
	}
	if p := r.Progress(); p.Received != int64(len(data)) {
		t.Errorf("received says %d of %d", p.Received, len(data))
	}
}

func TestGoodServer(t *testing.T) {
	t.Parallel()
	for _, connections := range []int{0, 1, 2, 7, 32} {
		t.Run(strconv.Itoa(connections), func(t *testing.T) {
			t.Parallel()
			data := content(1, 24*megabyte+7)
			r, _ := start(t, func(w http.ResponseWriter, r *http.Request) { file(slowly{w, 30 * megabyte}, r, data) },
				func(o *Options) { o.Connections = connections })
			r.expect(t, data)
			next := int64(0)
			parts := r.Progress().Parts
			for range parts {
				for _, part := range parts {
					if part.Start == next && part.Length > 0 {
						next += part.Length
						break
					}
				}
			}
			if next != int64(len(data)) {
				t.Errorf("parts cover %d of %d bytes", next, len(data))
			}
		})
	}
}

func TestSmallAndEmptyFiles(t *testing.T) {
	t.Parallel()
	for _, size := range []int{0, 1, 1000} {
		data := content(2, size)
		r, _ := start(t, func(w http.ResponseWriter, r *http.Request) { file(w, r, data) }, nil)
		r.expect(t, data)
	}
}

func TestServerWithoutRanges(t *testing.T) {
	t.Parallel()
	data := content(3, 3*megabyte)
	r, _ := start(t, func(w http.ResponseWriter, r *http.Request) { w.Write(data) }, nil)
	r.expect(t, data)
	if p := r.Progress(); p.Info.Resumable || p.Info.Size != -1 || len(p.Parts) != 0 {
		t.Errorf("got %+v", p.Info)
	}
}

func TestStreamStartsAgainAfterABreak(t *testing.T) {
	t.Parallel()
	data := content(4, 3*megabyte)
	var requests atomic.Int32
	r, _ := start(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		if requests.Add(1) < 3 {
			w = &cutting{w, megabyte}
		}
		w.Write(data)
	}, nil)
	r.expect(t, data)
}

func TestDroppedConnections(t *testing.T) {
	t.Parallel()
	data := content(5, 20*megabyte)
	r, _ := start(t, func(w http.ResponseWriter, r *http.Request) {
		file(&cutting{w, 100<<10 + rand.IntN(megabyte)}, r, data)
	}, func(o *Options) { o.Connections = 6 })
	r.expect(t, data)
	if r.opens.Load() != 1 {
		t.Error("started again although the server can continue")
	}
}

func TestStalledConnection(t *testing.T) {
	t.Parallel()
	data := content(6, 6*megabyte)
	var requests atomic.Int32
	r, _ := start(t, func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 2 {
			w.Header().Set("Content-Range", "bytes 3145728-6291455/6291456")
			w.WriteHeader(http.StatusPartialContent)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		file(slowly{w, 4 * megabyte}, r, data)
	}, func(o *Options) { o.Connections = 2 })
	r.expect(t, data)
}

func TestServerThatAllowsTwoConnections(t *testing.T) {
	t.Parallel()
	for name, refuse := range map[string]func(http.ResponseWriter){
		"429":   func(w http.ResponseWriter) { w.Header().Set("Retry-After", "60"); w.WriteHeader(429) },
		"403":   func(w http.ResponseWriter) { w.WriteHeader(403) },
		"drops": func(http.ResponseWriter) { panic(http.ErrAbortHandler) },
		"page":  func(w http.ResponseWriter) { io.WriteString(w, "<h1>Slow down</h1>") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data := content(7, 16*megabyte)
			var open atomic.Int32
			r, _ := start(t, func(w http.ResponseWriter, r *http.Request) {
				defer open.Add(-1)
				if open.Add(1) > 2 {
					refuse(w)
					return
				}
				file(slowly{w, 10 * megabyte}, r, data)
			}, func(o *Options) { o.Connections = 8 })
			r.backoff = func(int) time.Duration { return 50 * time.Millisecond }
			r.expect(t, data)
			if r.opens.Load() != 1 {
				t.Errorf("started %d times", r.opens.Load())
			}
		})
	}
}

func TestFileChangesHalfway(t *testing.T) {
	t.Parallel()
	before, after := content(8, 12*megabyte), content(9, 12*megabyte)
	var sent atomic.Int64
	r, _ := start(t, func(w http.ResponseWriter, r *http.Request) {
		if sent.Add(1) <= 2 {
			file(&cutting{w, 2 * megabyte}, r, before)
			return
		}
		file(w, r, after)
	}, func(o *Options) { o.Connections = 2 })
	r.expect(t, after)
}

func TestServersThatDisagree(t *testing.T) {
	t.Parallel()
	data := content(10, 9*megabyte)
	var requests atomic.Int32
	r, _ := start(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", fmt.Sprintf(`"%d"`, requests.Add(1)))
		http.ServeContent(slowly{w, 20 * megabyte}, r, "file.bin", time.Time{}, bytes.NewReader(data))
	}, func(o *Options) { o.Connections = 4 })
	r.expect(t, data)
}

func TestPauseAndContinue(t *testing.T) {
	t.Parallel()
	data := content(11, 12*megabyte)
	var sent atomic.Int64
	handler := func(w http.ResponseWriter, r *http.Request) {
		from, to := 0, 0
		if n, _ := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &from, &to); n == 2 {
			sent.Add(int64(to - from + 1))
		}
		file(slowly{w, 6 * megabyte}, r, data)
	}
	r, server := start(t, handler, func(o *Options) { o.Connections = 3 })
	ctx, cancel := context.WithTimeoutCause(context.Background(), 400*time.Millisecond, errors.New("paused"))
	defer cancel()
	if err := r.Run(ctx); err == nil || err.Error() != "paused" {
		t.Fatalf("got %v", err)
	}
	half := r.Progress()
	if half.Received == 0 || half.Received >= int64(len(data)) {
		t.Fatalf("paused at %d", half.Received)
	}
	file, err := os.OpenFile(r.path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	sent.Store(0)
	options := r.options
	options.URL, options.Info, options.Parts, options.File = server.URL+"/file.bin", half.Info, half.Parts, file
	r.Transfer = NewTransfer(r.client, options)
	r.expect(t, data)
	if r.opens.Load() != 1 {
		t.Error("started again instead of continuing")
	}
}

func TestLastingErrors(t *testing.T) {
	t.Parallel()
	for _, code := range []int{401, 403, 404, 410} {
		var requests atomic.Int32
		r, _ := start(t, func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(code) }, nil)
		var status *StatusError
		if err := r.Run(t.Context()); !errors.As(err, &status) || status.Code != code || requests.Load() != 1 {
			t.Errorf("%d: got %v after %d requests", code, err, requests.Load())
		}
	}
}

func TestGivesUpAfterTheTries(t *testing.T) {
	t.Parallel()
	var requests atomic.Int32
	r, _ := start(t, func(http.ResponseWriter, *http.Request) { requests.Add(1); panic(http.ErrAbortHandler) },
		func(o *Options) { o.Tries = 3 })
	// Go itself repeats a request once when a kept connection turns out to be closed.
	if err := r.Run(t.Context()); err == nil || requests.Load() < 3 {
		t.Errorf("got %v after %d requests", err, requests.Load())
	}
}

func TestLimits(t *testing.T) {
	t.Parallel()
	data := content(12, 2*megabyte)
	limiter := NewLimiter(2 * megabyte)
	r, _ := start(t, func(w http.ResponseWriter, r *http.Request) { file(w, r, data) },
		func(o *Options) { o.Connections, o.Limiter = 4, limiter })
	began := time.Now()
	r.expect(t, data)
	if took := time.Since(began); took < 700*time.Millisecond || took > 2*time.Second {
		t.Errorf("2 MB at 2 MB/s took %v", took)
	}
}

func TestLimitChangesAtOnce(t *testing.T) {
	t.Parallel()
	data := content(13, 8*megabyte)
	limiter := NewLimiter(100 << 10)
	r, _ := start(t, func(w http.ResponseWriter, r *http.Request) { file(w, r, data) },
		func(o *Options) { o.Connections, o.Limiter = 4, limiter })
	time.AfterFunc(300*time.Millisecond, func() { r.SetLimiter(NewLimiter(0)) })
	began := time.Now()
	r.expect(t, data)
	if took := time.Since(began); took > 3*time.Second {
		t.Errorf("took %v", took)
	}
}

func TestAutomaticConnectionsGrow(t *testing.T) {
	t.Parallel()
	data := content(14, 60*megabyte)
	var open, most atomic.Int32
	r, _ := start(t, func(w http.ResponseWriter, r *http.Request) {
		defer open.Add(-1)
		if now := open.Add(1); now > most.Load() {
			most.Store(now)
		}
		file(slowly{w, 2 * megabyte}, r, data)
	}, nil)
	r.expect(t, data)
	if most.Load() < 8 {
		t.Errorf("a server with a limit for each connection got only %d", most.Load())
	}
}

func TestFasterThanOneConnection(t *testing.T) {
	t.Parallel()
	data := content(15, 12*megabyte)
	var lock sync.Mutex
	took := map[int]time.Duration{}
	for _, connections := range []int{1, 6} {
		r, _ := start(t, func(w http.ResponseWriter, r *http.Request) { file(slowly{w, 6 * megabyte}, r, data) },
			func(o *Options) { o.Connections = connections })
		began := time.Now()
		r.expect(t, data)
		lock.Lock()
		took[connections] = time.Since(began)
		lock.Unlock()
	}
	if took[6]*3 > took[1] {
		t.Errorf("1 connection took %v, 6 took %v", took[1], took[6])
	}
}

func TestInsecureRedirect(t *testing.T) {
	t.Parallel()
	plain := httptest.NewServer(http.NotFoundHandler())
	defer plain.Close()
	secure := httptest.NewTLSServer(http.RedirectHandler(plain.URL, http.StatusFound))
	defer secure.Close()
	client := NewClient()
	client.http.Transport = secure.Client().Transport
	if _, err := client.Inspect(t.Context(), secure.URL); !errors.Is(err, ErrInsecure) {
		t.Errorf("got %v", err)
	}
}

func TestNames(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if to := r.URL.Query().Get("to"); to != "" {
			http.Redirect(w, r, to, http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", r.URL.Query().Get("type"))
		w.Header().Set("Content-Disposition", r.URL.Query().Get("name"))
		io.WriteString(w, "bytes")
	}))
	defer server.Close()
	client := NewClient()
	for link, want := range map[string]string{
		"/a/My%20File.zip":                                        "My File.zip",
		"/download?name=attachment%3Bfilename=b.pdf":              "b.pdf",
		"/get?type=application/pdf":                               "get.pdf",
		"/latest?to=/files/setup-2.1.exe":                         "setup-2.1.exe",
		"/?type=text/html":                                        "127.0.0.1.html",
		"/x?name=attachment%3B%20filename%3Dmy%20two%20words.zip": "my two words.zip",
		"/x?name=attachment%3B%20filename*%3DUTF-8''%25D9%2585%25D9%2584%25D9%2581.pdf": "ملف.pdf",
	} {
		info, err := client.Inspect(t.Context(), server.URL+link)
		if err != nil || info.Name != want {
			t.Errorf("%s: got %q, %v, want %q", link, info.Name, err, strings.TrimSpace(want))
		}
	}
}
