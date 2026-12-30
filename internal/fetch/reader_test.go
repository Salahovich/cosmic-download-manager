package fetch

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestReaderAsksSeldom(t *testing.T) {
	data := content(1, 40*megabyte)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		file(w, r, data)
	}))
	defer server.Close()
	client := NewClient()
	defer client.http.CloseIdleConnections()
	info, err := client.Inspect(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		what        string
		step, until int
		// most is how often it asks at most, and bytes how much.
		most  int32
		bytes int64
	}{
		{"reading on", 1 << 14, 10 * megabyte, 16, 11 * megabyte},
		{"many small files", 20_000, 10 * megabyte, 20, 12 * megabyte},
		{"large files", 2 * megabyte, 40 * megabyte, 20, megabyte},
		// It stops to take much before it reaches the limit.
		{"files in between", 60_000, 40 * megabyte, 400, 40 * megabyte},
	} {
		requests.Store(0)
		reader := client.NewReader(context.Background(), server.URL, info)
		for at := 0; at < test.until; at += test.step {
			got := make([]byte, 100)
			if _, err := reader.ReadAt(got, int64(at)); err != nil || !bytes.Equal(got, data[at:at+100]) {
				t.Fatalf("%s: byte %d is wrong: %v", test.what, at, err)
			}
		}
		if asked := requests.Load(); asked > test.most || reader.read > test.bytes {
			t.Errorf("%s: asked %d times for %d bytes", test.what, asked, reader.read)
		}
	}
}
