package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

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
