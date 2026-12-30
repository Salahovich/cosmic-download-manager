package torrent

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
)

// lookup asks others for the list of files behind a magnet link.
type lookup struct {
	done chan struct{}
	info *metainfo.MetaInfo
	err  error
	// waiting counts who wants to know. The last one that leaves ends it.
	waiting int
	cancel  context.CancelFunc
}

// Look returns what is in a torrent. For a magnet link that nobody has answered
// yet, it waits until the context ends.
func (c *Client) Look(ctx context.Context, link string) (Details, error) {
	info, err := c.find(ctx, link)
	if err != nil {
		return Details{}, err
	}
	return detailsOf(info)
}

func (c *Client) find(ctx context.Context, link string) (*metainfo.MetaInfo, error) {
	spec, hash, err := parse(link)
	if err != nil {
		return nil, err
	}
	if info := c.load(hash); info != nil {
		return info, nil
	}
	c.mu.Lock()
	l := c.lookups[hash]
	if l == nil {
		asking, cancel := context.WithCancel(context.Background())
		l = &lookup{done: make(chan struct{}), cancel: cancel}
		c.lookups[hash] = l
		go func() {
			l.info, l.err = c.ask(asking, spec, hash)
			c.mu.Lock()
			if c.lookups[hash] == l {
				delete(c.lookups, hash)
			}
			c.mu.Unlock()
			close(l.done)
		}()
	}
	l.waiting++
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if l.waiting--; l.waiting == 0 {
			l.cancel()
			if c.lookups[hash] == l {
				delete(c.lookups, hash)
			}
		}
	}()
	select {
	case <-l.done:
		return l.info, l.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *Client) ask(ctx context.Context, spec *torrent.TorrentSpec, hash string) (*metainfo.MetaInfo, error) {
	client, err := c.start()
	if err != nil {
		return nil, err
	}
	defer c.release()
	spec.DeferStorageOpen = true
	t, _, err := client.AddTorrentSpec(spec)
	if err != nil {
		return nil, err
	}
	t.AddPeers(c.swarm(hash))
	defer c.leave(hash, t)
	again := time.NewTicker(againEvery)
	defer again.Stop()
	for t.Info() == nil {
		select {
		case <-t.GotInfo():
		case <-again.C:
			t.AddPeers(peersOf(spec.PeerAddrs))
		case <-t.Closed():
			return nil, context.Canceled
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	info := t.Metainfo()
	tidy(&info)
	if err := c.save(hash, &info); err != nil {
		log.Println("could not keep a torrent:", err)
	}
	return &info, nil
}

// tidy drops an empty list that the library refuses for torrents of the first version.
func tidy(info *metainfo.MetaInfo) {
	if len(info.PieceLayers) == 0 {
		info.PieceLayers = nil
	}
}

func (c *Client) path(hash string) string { return filepath.Join(c.folder, hash+".torrent") }

func (c *Client) load(hash string) *metainfo.MetaInfo {
	info, err := metainfo.LoadFromFile(c.path(hash))
	if err != nil {
		return nil
	}
	tidy(info)
	if _, err := detailsOf(info); err != nil {
		return nil
	}
	return info
}

func (c *Client) save(hash string, info *metainfo.MetaInfo) error {
	if err := os.MkdirAll(c.folder, 0o755); err != nil {
		return err
	}
	return replace(c.path(hash), info.Write)
}

// Known returns what is in a torrent if Cosmic knows it without asking anyone.
func (c *Client) Known(link string) (Details, bool) {
	_, hash, err := parse(link)
	if err != nil {
		return Details{}, false
	}
	info := c.load(hash)
	if info == nil {
		return Details{}, false
	}
	details, err := detailsOf(info)
	return details, err == nil
}

// Forget removes what was kept about a torrent.
func (c *Client) Forget(hash string) {
	if !isHash(hash) {
		return
	}
	c.mu.Lock()
	delete(c.swarms, hash)
	c.mu.Unlock()
	if err := os.Remove(c.path(hash)); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Println("could not remove a torrent:", err)
	}
}
