// Package update finds a newer Cosmic, downloads its installer, and starts it.
// It only trusts what was signed with the key of the person who makes Cosmic, so
// nobody who gets into the server or the connection can replace the program.
package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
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

// Release is one version, as the feed describes it.
type Release struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	Size    int64  `json:"size"`
	// SHA256 is in small hex letters.
	SHA256 string `json:"sha256"`
	// Notes say what is new, one sentence each.
	Notes []string `json:"notes"`
}

// Signed is the feed: the text of a release, and the signature of exactly that text.
type Signed struct {
	Release   string `json:"release"`
	Signature []byte `json:"signature"`
}

// Feed says where to look, and whose signature counts. Without both, there are no updates.
type Feed struct {
	Address string `json:"address"`
	// Key is an ed25519 public key.
	Key []byte `json:"key"`
}

//go:embed feed.json
var feed []byte

// BuiltIn is the feed of this program.
func BuiltIn() Feed {
	var f Feed
	if err := json.Unmarshal(feed, &f); err != nil {
		return Feed{}
	}
	return f
}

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

// checkAddress only allows this computer without encryption, for tests.
func checkAddress(address *url.URL) error {
	if address.Scheme != "https" && address.Hostname() != "127.0.0.1" {
		return errors.New("the address is not encrypted")
	}
	return nil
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

// Open checks the signature of a feed and returns the release in it.
func Open(text []byte, key ed25519.PublicKey) (Release, error) {
	var signed Signed
	if err := json.Unmarshal(text, &signed); err != nil {
		return Release{}, errors.New("the answer makes no sense")
	}
	if len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, []byte(signed.Release), signed.Signature) {
		return Release{}, errors.New("its signature is wrong")
	}
	var release Release
	if err := json.Unmarshal([]byte(signed.Release), &release); err != nil {
		return Release{}, errors.New("the answer makes no sense")
	}
	address, err := url.Parse(release.URL)
	if err != nil || !semver.IsValid("v"+release.Version) || release.Size <= 0 || release.Size > largest || len(release.SHA256) != sha256.Size*2 {
		return Release{}, errors.New("the answer makes no sense")
	}
	return release, checkAddress(address)
}

// Sign makes the feed for a release.
func Sign(release Release, key ed25519.PrivateKey) ([]byte, error) {
	text, err := json.Marshal(release)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(Signed{Release: string(text), Signature: ed25519.Sign(key, text)}, "", "  ")
}

func (u *Updater) get(ctx context.Context, address string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errors.New("the address is wrong")
	}
	if err := checkAddress(request.URL); err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "Cosmic/"+u.Status().Current)
	response, err := u.client.Do(request)
	if err != nil {
		return nil, plain(err)
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("the server answers with %d", response.StatusCode)
	}
	return response, nil
}

// plain leaves out the address, which means nothing to the person.
func plain(err error) error {
	var wrapped *url.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("the server does not answer")
	case errors.As(err, &wrapped):
		return wrapped.Err
	}
	return err
}

func (u *Updater) path(release Release) string {
	return filepath.Join(u.folder, "Cosmic-"+release.Version+"-setup.exe")
}

// sweep deletes installers of other versions.
func (u *Updater) sweep(release Release, newer bool) {
	files, _ := filepath.Glob(filepath.Join(u.folder, "Cosmic-*-setup.exe*"))
	for _, file := range files {
		if !newer || file != u.path(release) {
			_ = os.Remove(file)
		}
	}
}

// check compares a file with what was signed.
func check(path string, release Release) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	sum := sha256.New()
	size, err := io.Copy(sum, file)
	if err != nil {
		return err
	}
	if size != release.Size || hex.EncodeToString(sum.Sum(nil)) != strings.ToLower(release.SHA256) {
		return errors.New("the installer is not the right one")
	}
	return nil
}

func (u *Updater) download(ctx context.Context, release Release, path string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	response, err := u.get(ctx, release.URL)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if err := os.MkdirAll(u.folder, 0o755); err != nil {
		return err
	}
	part := path + ".part"
	file, err := os.Create(part)
	if err != nil {
		return err
	}
	defer os.Remove(part)
	timer := time.AfterFunc(stalled, cancel)
	defer timer.Stop()
	var last time.Time
	var received int64
	report := writer(func(p []byte) (int, error) {
		timer.Reset(stalled)
		received += int64(len(p))
		if time.Since(last) > told {
			last = time.Now()
			u.change(func(s *Status) { s.Received = received })
		}
		return len(p), nil
	})
	_, err = io.Copy(io.MultiWriter(file, report), io.LimitReader(response.Body, release.Size+1))
	if err = errors.Join(err, file.Sync(), file.Close()); err != nil {
		if errors.Is(err, context.Canceled) {
			return errors.New("the server stopped sending")
		}
		return err
	}
	if err := check(part, release); err != nil {
		return err
	}
	return os.Rename(part, path)
}

type writer func([]byte) (int, error)

func (w writer) Write(p []byte) (int, error) { return w(p) }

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

// EncodeKey and DecodeKey are for the file with the private key.
func EncodeKey(key ed25519.PrivateKey) []byte {
	return []byte(base64.StdEncoding.EncodeToString(key.Seed()) + "\n")
}

func DecodeKey(text []byte) (ed25519.PrivateKey, error) {
	seed, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(text)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("this is not a key")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}
