// Package torrent downloads files from other people instead of from a server,
// and gives them back to others. The protocol itself is the work of
// github.com/anacrolix/torrent.
package torrent

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
	"golang.org/x/time/rate"
)

const (
	// linger keeps the connections to others for the next torrent.
	linger = time.Minute
	// closeTime is how long Cosmic waits for a goodbye to the router and to others.
	closeTime = 3 * time.Second
	// A block is 16 KiB, and the limiter must be able to let one through.
	leastBurst = 32 << 10
	mostPeers  = 80
)

// Client runs while something needs it. Safe to use from many goroutines.
type Client struct {
	// folder has the .torrent files of everything in the list.
	folder string
	proxy  func(*http.Request) (*url.URL, error)
	upload *rate.Limiter
	// Local keeps everything on this computer. Only tests use it.
	Local bool

	mu      sync.Mutex
	running *torrent.Client
	users   int
	idle    *time.Timer
	lookups map[string]*lookup
	// busy has the torrents that are downloaded or shared now.
	busy map[string]bool
	// swarms are the people that had a torrent a moment ago.
	swarms map[string][]torrent.PeerInfo
}

// NewClient keeps .torrent files in the folder. The proxy is only for trackers,
// which are websites. Other people are always reached directly.
func NewClient(folder string, proxy func(*http.Request) (*url.URL, error)) *Client {
	return &Client{
		folder: folder, proxy: proxy, upload: rate.NewLimiter(rate.Inf, leastBurst),
		lookups: map[string]*lookup{}, busy: map[string]bool{}, swarms: map[string][]torrent.PeerInfo{},
	}
}

// LimitUpload takes bytes per second for everything together. 0 means no limit.
func (c *Client) LimitUpload(bytesPerSecond int64) {
	if bytesPerSecond <= 0 {
		c.upload.SetLimit(rate.Inf)
		return
	}
	c.upload.SetBurst(int(max(bytesPerSecond/4, leastBurst)))
	c.upload.SetLimit(rate.Limit(bytesPerSecond))
}

// Close ends all connections. Nothing may be running any more.
func (c *Client) Close() {
	c.mu.Lock()
	running := c.running
	c.running = nil
	if c.idle != nil {
		c.idle.Stop()
	}
	c.mu.Unlock()
	if running == nil {
		return
	}
	done := make(chan struct{})
	go func() {
		running.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(closeTime):
	}
}

// start returns the running client. Each start needs a release.
func (c *Client) start() (*torrent.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.idle != nil {
		c.idle.Stop()
		c.idle = nil
	}
	if c.running == nil {
		running, err := torrent.NewClient(c.config(false))
		if err != nil {
			// Some computers have no IPv6.
			var problem error
			if running, problem = torrent.NewClient(c.config(true)); problem != nil {
				return nil, errors.Join(err, problem)
			}
		}
		c.running = running
	}
	c.users++
	return c.running, nil
}

func (c *Client) release() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.users--
	if c.users > 0 || c.running == nil {
		return
	}
	c.idle = time.AfterFunc(linger, func() {
		c.mu.Lock()
		running := c.running
		if c.users > 0 || running == nil {
			c.mu.Unlock()
			return
		}
		c.running = nil
		c.mu.Unlock()
		running.Close()
	})
}

func (c *Client) config(withoutIPv6 bool) *torrent.ClientConfig {
	config := torrent.NewDefaultClientConfig()
	config.ListenPort = 0
	config.Seed = true
	config.UploadRateLimiter = c.upload
	config.EstablishedConnsPerTorrent = mostPeers
	config.HTTPProxy = c.proxy
	config.HTTPUserAgent = "Cosmic"
	config.ExtendedHandshakeClientVersion = "Cosmic"
	config.UpnpID = "Cosmic"
	config.Bep20 = "-CM0100-"
	config.DisableWebtorrent = true
	config.DisableIPv6 = withoutIPv6
	config.Slogger = slog.New(slog.DiscardHandler)
	if c.Local {
		config.ListenHost = func(string) string { return "127.0.0.1" }
		config.DisableIPv6, config.NoDHT, config.DisableTrackers, config.NoDefaultPortForwarding = true, true, true, true
	}
	return config
}

// ErrTwice is for a torrent that another download already gets.
var ErrTwice = errors.New("this torrent is in the list twice")

func (c *Client) claim(hash string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.busy[hash] {
		return ErrTwice
	}
	c.busy[hash] = true
	return nil
}

// leave drops a torrent, but remembers who else has it.
func (c *Client) leave(hash string, t *torrent.Torrent) {
	swarm := t.KnownSwarm()
	t.Drop()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(swarm) > 0 {
		c.swarms[hash] = swarm
	}
}

func (c *Client) swarm(hash string) []torrent.PeerInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.swarms[hash]
}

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

// Port is where others reach this computer, or 0 while nothing runs.
func (c *Client) Port() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running == nil {
		return 0
	}
	return c.running.LocalPort()
}
