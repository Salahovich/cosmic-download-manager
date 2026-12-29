package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

type server struct {
	*httptest.Server
	feed, installer []byte
	key             ed25519.PrivateKey
	downloads       int
}

func newServer(t *testing.T) *server {
	t.Helper()
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &server{key: key, installer: bytes.Repeat([]byte("installer "), 200_000)}
	mux := http.NewServeMux()
	mux.HandleFunc("/latest.json", func(w http.ResponseWriter, _ *http.Request) { w.Write(s.feed) })
	mux.HandleFunc("/setup.exe", func(w http.ResponseWriter, _ *http.Request) {
		s.downloads++
		w.Write(s.installer)
	})
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func (s *server) release(version string) Release {
	sum := sha256.Sum256(s.installer)
	return Release{Version: version, URL: s.URL + "/setup.exe", Size: int64(len(s.installer)), SHA256: hex.EncodeToString(sum[:]), Notes: []string{"Better."}}
}

func (s *server) offer(t *testing.T, release Release) {
	t.Helper()
	var err error
	if s.feed, err = Sign(release, s.key); err != nil {
		t.Fatal(err)
	}
}

func (s *server) updater(folder string) *Updater {
	return New(folder, "0.9.0", Feed{Address: s.URL + "/latest.json", Key: s.key.Public().(ed25519.PublicKey)}, true,
		func(*http.Request) (*url.URL, error) { return nil, nil }, func(Status) {})
}

func TestGetsANewerVersionOnce(t *testing.T) {
	s, folder := newServer(t), t.TempDir()
	s.offer(t, s.release("0.10.0"))
	for range 2 {
		u := s.updater(folder)
		if err := u.Look(context.Background()); err != nil {
			t.Fatal(err)
		}
		if now := u.Status(); !now.Ready || now.Version != "0.10.0" || now.Notes[0] != "Better." || now.Received != now.Size {
			t.Fatalf("%+v", now)
		}
	}
	if s.downloads != 1 {
		t.Errorf("downloaded %d times", s.downloads)
	}
	// Once it is installed, its installer goes.
	u := s.updater(folder)
	u.status.Current = "0.10.0"
	if err := u.Look(context.Background()); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(folder); len(left) > 0 || u.Status().Version != "" {
		t.Errorf("%v is left, %+v", left, u.Status())
	}
}

func TestIgnoresOlderVersions(t *testing.T) {
	for _, version := range []string{"0.9.0", "0.8.9", "0.9.0-rc.1"} {
		s := newServer(t)
		s.offer(t, s.release(version))
		u := s.updater(t.TempDir())
		if err := u.Look(context.Background()); err != nil || u.Status().Version != "" || s.downloads > 0 {
			t.Errorf("%s: %v, %+v", version, err, u.Status())
		}
	}
}

func TestBelievesOnlyTheRightKey(t *testing.T) {
	s, folder := newServer(t), t.TempDir()
	s.offer(t, s.release("1.0.0"))
	fine := s.feed

	s.feed = bytes.Replace(fine, []byte("1.0.0"), []byte("9.0.0"), 1)
	expect(t, s.updater(folder), "signature")

	_, stranger, _ := ed25519.GenerateKey(nil)
	s.feed, _ = Sign(s.release("1.0.0"), stranger)
	expect(t, s.updater(folder), "signature")

	s.feed = fine
	s.installer = append(bytes.Clone(s.installer[1:]), 'x')
	expect(t, s.updater(folder), "not the right one")
	s.installer = append(s.installer, "more"...)
	expect(t, s.updater(folder), "not the right one")

	open := s.release("1.0.0")
	open.URL = "http://example.com/setup.exe"
	s.offer(t, open)
	expect(t, s.updater(folder), "not encrypted")
	if left, _ := os.ReadDir(folder); len(left) > 0 {
		t.Errorf("%v is left", left)
	}
}

func expect(t *testing.T, u *Updater, problem string) {
	t.Helper()
	err := u.Look(context.Background())
	if err == nil || !strings.Contains(err.Error(), problem) || u.Status().Ready || !strings.Contains(u.Status().Problem, problem) {
		t.Errorf("got %v and %+v, want %q", err, u.Status(), problem)
	}
	if started, _ := u.Install(true); started {
		t.Error("the installer was started")
	}
}

func TestDoesNotInstallAChangedFile(t *testing.T) {
	s := newServer(t)
	s.offer(t, s.release("1.0.0"))
	u := s.updater(t.TempDir())
	if err := u.Look(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(u.path(u.release), []byte("MZ something else"), 0o644); err != nil {
		t.Fatal(err)
	}
	if started, err := u.Install(false); started || err == nil {
		t.Errorf("started: %v, %v", started, err)
	}
}

func TestWithoutAFeedNothingHappens(t *testing.T) {
	u := New(t.TempDir(), "0.1.0", Feed{}, true, nil, func(Status) {})
	if u.Status().Possible || u.Look(context.Background()) == nil {
		t.Error("it looks for updates without an address")
	}
	u.Run(context.Background(), func() bool { return true })
}

func TestKeyInAFile(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(nil)
	if again, err := DecodeKey(EncodeKey(key)); err != nil || !again.Equal(key) {
		t.Error(err)
	}
	if _, err := DecodeKey([]byte("hello")); err == nil {
		t.Error("took nonsense for a key")
	}
}
