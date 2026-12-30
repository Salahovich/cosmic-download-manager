package fetch

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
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
