// Package update finds a newer Cosmic, downloads its installer, and starts it.
// It only trusts what was signed with the key of the person who makes Cosmic, so
// nobody who gets into the server or the connection can replace the program.
package update

import (
	"context"
	"crypto/ed25519"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/mod/semver"
)

const (
	longestFeed = 1 << 20
	// largest is far more than an installer has.
	largest = 500 << 20
	// firstLook leaves the start of the computer alone.
	firstLook = 30 * time.Second
	often     = 12 * time.Hour
	stalled   = time.Minute
	told      = 250 * time.Millisecond
)

// Status is what the interface shows.
type Status struct {
	Current string `json:"current"`
	// Possible is false for a copy that was not installed, and when there is no feed.
	Possible bool `json:"possible"`
	// Looking is true while it asks for a newer version.
	Looking bool `json:"looking"`
	// Checked is when it last got an answer, in milliseconds.
	Checked int64 `json:"checked,omitempty"`
	// Version is a newer one, or empty.
	Version  string   `json:"version,omitempty"`
	Notes    []string `json:"notes"`
	Size     int64    `json:"size"`
	Received int64    `json:"received"`
	// Ready is true when its installer is on the disk.
	Ready   bool   `json:"ready"`
	Problem string `json:"problem,omitempty"`
}

// Updater is safe to use from many goroutines.
type Updater struct {
	folder  string
	feed    Feed
	client  *http.Client
	changed func(Status)

	// one look at a time.
	looking sync.Mutex

	mu      sync.Mutex
	status  Status
	release Release
	started bool
}

// New keeps installers in the folder. Possible tells whether this copy of Cosmic can be replaced.
func New(folder, current string, f Feed, possible bool, proxy func(*http.Request) (*url.URL, error), changed func(Status)) *Updater {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = proxy
	transport.ResponseHeaderTimeout = 30 * time.Second
	u := &Updater{
		folder: folder, feed: f, changed: changed,
		client: &http.Client{Transport: transport, CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			return checkAddress(request.URL)
		}},
	}
	u.status = Status{Current: current, Notes: []string{}, Possible: possible && f.Address != "" && len(f.Key) == ed25519.PublicKeySize}
	return u
}

func (u *Updater) Status() Status {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status
}

func (u *Updater) change(update func(*Status)) {
	u.mu.Lock()
	update(&u.status)
	now := u.status
	u.mu.Unlock()
	u.changed(now)
}

// Run looks from time to time, for as long as the person wants that.
func (u *Updater) Run(ctx context.Context, wanted func() bool) {
	if !u.Status().Possible {
		return
	}
	timer := time.NewTimer(firstLook)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if wanted() {
			// The person did not ask for it, so a problem is not worth a message.
			if err := u.Look(ctx); err != nil && ctx.Err() == nil {
				u.change(func(s *Status) { s.Problem = "" })
			}
		}
		timer.Reset(often)
	}
}

// Look asks for a newer version and downloads it.
func (u *Updater) Look(ctx context.Context) error {
	if !u.Status().Possible {
		return errors.New("This copy of Cosmic cannot update itself.")
	}
	u.looking.Lock()
	defer u.looking.Unlock()
	u.change(func(s *Status) { s.Looking, s.Problem = true, "" })
	err := u.look(ctx)
	u.change(func(s *Status) {
		s.Looking = false
		if err != nil {
			s.Problem = "Cosmic could not get the update: " + err.Error() + "."
		}
	})
	return err
}

func (u *Updater) look(ctx context.Context) error {
	release, err := u.ask(ctx)
	if err != nil {
		return err
	}
	newer := semver.Compare("v"+release.Version, "v"+u.Status().Current) > 0
	u.mu.Lock()
	if !newer {
		u.release = Release{}
	} else {
		u.release = release
	}
	u.mu.Unlock()
	u.change(func(s *Status) {
		s.Checked = time.Now().UnixMilli()
		s.Version, s.Notes, s.Size, s.Received, s.Ready = "", []string{}, 0, 0, false
		if newer {
			s.Version, s.Notes, s.Size = release.Version, append([]string{}, release.Notes...), release.Size
		}
	})
	u.sweep(release, newer)
	if !newer {
		return nil
	}
	path := u.path(release)
	if check(path, release) != nil {
		if err := u.download(ctx, release, path); err != nil {
			return err
		}
	}
	u.change(func(s *Status) { s.Received, s.Ready = release.Size, true })
	return nil
}

// ask reads the feed, and believes it only with the right signature.
func (u *Updater) ask(ctx context.Context) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, stalled)
	defer cancel()
	response, err := u.get(ctx, u.feed.Address)
	if err != nil {
		return Release{}, err
	}
	defer response.Body.Close()
	text, err := io.ReadAll(io.LimitReader(response.Body, longestFeed))
	if err != nil {
		return Release{}, plain(err)
	}
	return Open(text, u.feed.Key)
}

// Install starts the installer, which waits until Cosmic has quit. With again, it
// opens Cosmic afterwards. It returns false when there is nothing to install.
func (u *Updater) Install(again bool) (bool, error) {
	u.mu.Lock()
	release, ready := u.release, u.status.Ready && !u.started
	u.started = u.started || ready
	u.mu.Unlock()
	if !ready {
		return false, nil
	}
	path := u.path(release)
	// Somebody may have changed it since.
	err := check(path, release)
	if err == nil {
		arguments := []string{"/S"}
		if again {
			arguments = append(arguments, "/OPEN")
		}
		err = start(path, arguments)
	}
	if err != nil {
		u.mu.Lock()
		u.started = false
		u.mu.Unlock()
		return false, fmt.Errorf("Cosmic could not start the installer: %w.", err)
	}
	return true, nil
}

// Installed tells whether the program in this file came with the installer.
func Installed(program string) bool {
	_, err := os.Stat(filepath.Join(filepath.Dir(program), "uninstall.exe"))
	return err == nil
}
