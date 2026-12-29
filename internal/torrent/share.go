package torrent

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// Share gives a finished torrent back to others.
type Share struct {
	client *Client
	link   string
	path   string
	skip   []int

	mu      sync.Mutex
	session *session
	last    Swarm
}

// Share takes the path of the finished file or folder.
func (c *Client) Share(link, path string, skip []int) *Share {
	return &Share{client: c, link: link, path: path, skip: skip}
}

// ErrUnknown says that Cosmic no longer has the .torrent file.
var ErrUnknown = errors.New("nothing is known about this torrent any more")

// Run shares until the context ends.
func (s *Share) Run(ctx context.Context) error {
	_, hash, err := parse(s.link)
	if err != nil {
		return err
	}
	info := s.client.load(hash)
	if info == nil {
		return ErrUnknown
	}
	content, err := info.UnmarshalInfo()
	if err != nil {
		return err
	}
	if err := s.client.claim(hash); err != nil {
		return err
	}
	defer func() {
		s.client.mu.Lock()
		delete(s.client.busy, hash)
		s.client.mu.Unlock()
	}()

	l := layoutOf(&content, s.skip)
	have := newPieces(content.NumPieces())
	have.set(0, len(have.states), there)
	for index := range l.files {
		// A piece can only be shared when all of its files are there.
		if from, to := l.pieces(index); l.names[index] != "" && !l.wanted(index) {
			have.set(from, to, missing)
		}
	}
	base, place := s.path, where(func(index int) string { return l.names[index] })
	if !content.IsDir() {
		base = filepath.Dir(s.path)
		place = func(int) string { return filepath.Base(s.path) }
	}
	inside := place
	place = func(index int) string {
		if l.names[index] == "" {
			return l.inside(index)
		}
		return inside(index)
	}
	run, err := s.client.join(s.link, info, l, base, place, have)
	if err != nil {
		return err
	}
	run.t.DisallowDataDownload()
	s.mu.Lock()
	s.session = run
	s.mu.Unlock()
	defer func() {
		swarm := run.swarm()
		s.mu.Lock()
		s.session, s.last = nil, Swarm{Uploaded: swarm.Uploaded}
		s.mu.Unlock()
		run.leave()
	}()
	ticker := time.NewTicker(lookEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-run.t.Closed():
			return errors.New("the torrent was closed")
		case <-ticker.C:
			run.look()
		}
	}
}

func (s *Share) Swarm() Swarm {
	s.mu.Lock()
	run, last := s.session, s.last
	s.mu.Unlock()
	if run == nil {
		return last
	}
	return run.swarm()
}

func (s *Share) Peers() []model.Peer {
	s.mu.Lock()
	run := s.session
	s.mu.Unlock()
	if run == nil {
		return []model.Peer{}
	}
	return run.peers()
}
