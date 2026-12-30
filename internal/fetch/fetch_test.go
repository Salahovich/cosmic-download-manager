package fetch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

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
