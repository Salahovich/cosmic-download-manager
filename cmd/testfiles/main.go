// Testfiles serves files to try Cosmic with. They come from this computer and
// never touch the network, but behave like downloads: they have a speed that
// goes up and down, and some of them misbehave on purpose.
//
//	go run ./cmd/testfiles
package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"io"
	"log"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const megabyte = 1 << 20

//go:embed page.html
var page string

type entry struct {
	Name string
	Note string
	// Size in bytes.
	Size int64
	body io.ReaderAt
	// trouble is what the server does wrong.
	trouble trouble
}

type trouble int

const (
	none trouble = iota
	// oneStream sends no size and no ranges, like a page that makes a file on the spot.
	oneStream
	// drops ends every connection after a few megabytes.
	drops
	// breaks refuses everything after the first megabytes, like a link that expired.
	breaks
	// members refuses everybody who has not opened the page first, like a website with a sign-in.
	members
)

const memberCookie = "member"

func (e entry) Link() string { return "/files/" + url.PathEscape(e.Name) }
func (e entry) Text() string {
	if e.Size < megabyte {
		return fmt.Sprintf("%d KB", e.Size/1024)
	}
	return fmt.Sprintf("%.0f MB", float64(e.Size)/megabyte)
}

func main() {
	address := flag.String("address", "127.0.0.1:8099", "where to listen")
	speed := flag.Float64("speed", 1.5, "MB/s for each connection")
	quiet := flag.Bool("quiet", false, "do not open the page in the browser")
	flag.Parse()

	entries := makeEntries()
	files := map[string]*entry{}
	for index := range entries {
		files[entries[index].Name] = &entries[index]
	}
	list := template.Must(template.New("page").Parse(page))
	http.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: memberCookie, Value: "yes", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
		if err := list.Execute(w, entries); err != nil {
			log.Println(err)
		}
	})
	http.HandleFunc("GET /files/{name}", func(w http.ResponseWriter, r *http.Request) {
		if file := files[r.PathValue("name")]; file != nil {
			file.serve(w, r, *speed*megabyte)
			return
		}
		http.NotFound(w, r)
	})

	listener, err := net.Listen("tcp", *address)
	if err != nil {
		log.Fatal("Could not start. It may be running already: ", err)
	}
	link := "http://" + listener.Addr().String() + "/"
	fmt.Println("Test files are at", link)
	fmt.Println("Keep this window open while you download them. Close it to stop.")
	if !*quiet && runtime.GOOS == "windows" {
		if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", link).Start(); err != nil {
			log.Println("could not open the browser:", err)
		}
	}
	log.Fatal(http.Serve(listener, nil))
}

func (e *entry) serve(w http.ResponseWriter, r *http.Request, speed float64) {
	slow := &unsteady{ResponseWriter: w, speed: speed, phase: rand.Float64() * 2 * math.Pi, began: time.Now(), left: math.MaxInt64}
	w.Header().Set("Content-Type", "application/octet-stream")
	body := io.NewSectionReader(e.body, 0, e.Size)
	switch e.trouble {
	case oneStream:
		// Without a length, Go sends it in chunks.
		if _, err := io.Copy(slow, body); err != nil {
			return
		}
		return
	case members:
		if _, err := r.Cookie(memberCookie); err != nil {
			http.Error(w, "Sign in first.", http.StatusForbidden)
			return
		}
	case drops:
		slow.left = 3 * megabyte
	case breaks:
		if strings.HasPrefix(r.Header.Get("Range"), "bytes=") && r.Header.Get("Range") != "bytes=0-" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		slow.left = 5 * megabyte
	}
	w.Header().Set("ETag", fmt.Sprintf(`"%s-%d"`, url.PathEscape(e.Name), e.Size))
	http.ServeContent(slow, r, "", time.Time{}, body)
	if slow.left <= 0 {
		// Ends the connection in the middle, as a bad line would.
		panic(http.ErrAbortHandler)
	}
}

// unsteady sends at a speed that swings around the given one, differently for
// each connection, and stops when nothing is left.
type unsteady struct {
	http.ResponseWriter
	speed, phase float64
	began        time.Time
	left         int
}

var errCut = errors.New("cut off")

func (u *unsteady) Write(data []byte) (int, error) {
	const step = 40 * time.Millisecond
	sent := 0
	for len(data) > 0 {
		if u.left <= 0 {
			return sent, errCut
		}
		passed := time.Since(u.began).Seconds()
		swing := 1 + 0.45*math.Sin(passed/2.3+u.phase) + 0.25*math.Sin(passed/7+2*u.phase)
		size := min(max(int(u.speed*swing*step.Seconds()), 1024), len(data), u.left)
		n, err := u.ResponseWriter.Write(data[:size])
		sent += n
		u.left -= n
		if err != nil {
			return sent, err
		}
		if flusher, ok := u.ResponseWriter.(http.Flusher); ok {
			flusher.Flush()
		}
		data = data[n:]
		time.Sleep(step)
	}
	return sent, nil
}
