package fetch

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
)

// The server has no limit here, so this shows what Cosmic itself costs.
func BenchmarkFastServer(b *testing.B) {
	data := content(20, 512*megabyte)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"x"`)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}))
	defer server.Close()
	for _, connections := range []int{1, 4, 16} {
		b.Run(fmt.Sprint(connections), func(b *testing.B) {
			b.SetBytes(int64(len(data)))
			for b.Loop() {
				folder := filepath.Join(b.TempDir(), "x")
				transfer := NewTransfer(NewClient(), Options{
					URL: server.URL, Connections: connections, Tries: 1, Limiter: NewLimiter(0),
					Open: func(info Info) (io.WriterAt, error) {
						file, err := disk.Create(folder, "file")
						if err == nil {
							b.Cleanup(func() { file.Close() })
							err = disk.Fit(file, info.Size)
						}
						return file, err
					},
				})
				if err := transfer.Run(context.Background()); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
