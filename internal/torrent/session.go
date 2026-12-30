package torrent

import (
	"cmp"
	"math"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
)

// lookEvery is how often the numbers of a running torrent are taken.
const lookEvery = 250 * time.Millisecond

// againEvery is how often the people in the link are asked again while nobody
// is connected. The library asks each of them only once, and somebody can be
// away or not ready in that moment.
const againEvery = 3 * time.Second

func peersOf(addresses []string) []torrent.PeerInfo {
	peers := []torrent.PeerInfo{}
	for _, address := range addresses {
		peers = append(peers, torrent.PeerInfo{Addr: torrent.StringAddr(address), Source: torrent.PeerSourceDirect, Trusted: true})
	}
	return peers
}

// session is one torrent that is connected to other people.
type session struct {
	client *Client
	hash   string
	t      *torrent.Torrent
	layout *layout
	// known are the people in the link.
	known []torrent.PeerInfo

	mu   sync.Mutex
	last time.Time
	down meter
	up   meter
}

// meter turns a growing number into an even speed.
type meter struct {
	total int64
	speed float64
}

func (m *meter) add(total int64, seconds float64) {
	if seconds <= 0 {
		return
	}
	now := float64(total-m.total) / seconds
	m.total = total
	// Half of the old value is gone after about a second.
	m.speed += (now - m.speed) * min(seconds/1.5, 1)
	if m.speed < 1 {
		m.speed = 0
	}
}

// where gives the path of a file for the library, inside the base folder.
type where func(index int) string

// join connects to others. The pieces say what is on the disk.
func (c *Client) join(link string, info *metainfo.MetaInfo, l *layout, base string, place where, have *pieces) (*session, error) {
	spec, err := torrent.TorrentSpecFromMetaInfoErr(info)
	if err != nil {
		return nil, err
	}
	if given, _, err := parse(link); err == nil {
		spec.PeerAddrs = given.PeerAddrs
		spec.Trackers = append(spec.Trackers, given.Trackers...)
		spec.Webseeds = append(spec.Webseeds, given.Webseeds...)
	}
	hash := hashOf(spec)
	spec.Storage = storage.NewFileOpts(storage.NewFileClientOpts{
		ClientBaseDir:   base,
		PieceCompletion: have,
		UsePartFiles:    noPartFiles,
		KeepFileModes:   true,
		// Other programs may look into the files or change them.
		DisableMmap:   true,
		FilePathMaker: func(options storage.FilePathMakerOpts) string { return place(l.byPath[key(options.File)]) },
	})
	client, err := c.start()
	if err != nil {
		return nil, err
	}
	t, _, err := client.AddTorrentSpec(spec)
	if err != nil {
		c.release()
		return nil, err
	}
	t.AddPeers(c.swarm(hash))
	return &session{client: c, hash: hash, t: t, layout: l, known: peersOf(spec.PeerAddrs), last: time.Now()}, nil
}

func (s *session) leave() {
	s.client.leave(s.hash, s.t)
	s.client.release()
}

func (s *session) limit(limiter *fetch.Limiter) { s.t.SetRateLimiters(limiter.Bucket(), nil) }

// again asks the people in the link once more when nobody is connected.
func (s *session) again() {
	if s.t.Stats().ActivePeers == 0 {
		s.t.AddPeers(s.known)
	}
}

// look takes the numbers of now.
func (s *session) look() {
	stats := s.t.Stats()
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	passed := now.Sub(s.last).Seconds()
	s.last = now
	s.down.add(stats.BytesReadUsefulData.Int64(), passed)
	s.up.add(stats.BytesWrittenData.Int64(), passed)
}

// Swarm is what is known about the people around a torrent.
type Swarm struct {
	// Peers are connected, and Seeds are those of them that have everything.
	Peers, Seeds int
	// Uploaded counts since the session began.
	Uploaded    int64
	UploadSpeed float64
}

func (s *session) swarm() Swarm {
	stats := s.t.Stats()
	s.mu.Lock()
	defer s.mu.Unlock()
	return Swarm{Peers: stats.ActivePeers, Seeds: stats.ConnectedSeeders, Uploaded: stats.BytesWrittenData.Int64(), UploadSpeed: s.up.speed}
}

// speedOf turns a rate over no time at all into nothing. The library has some in the first moments.
func speedOf(rate float64) float64 {
	if math.IsNaN(rate) || math.IsInf(rate, 0) {
		return 0
	}
	return rate
}

// mostShown is enough for a person to read.
const mostShown = 100

func (s *session) peers() []model.Peer {
	peers := []model.Peer{}
	count := s.layout.info.NumPieces()
	for _, conn := range s.t.PeerConns() {
		stats := conn.Stats()
		peer := model.Peer{Address: conn.RemoteAddr.String(), Down: speedOf(stats.DownloadRate), Up: speedOf(stats.LastWriteUploadRate)}
		if host, _, err := net.SplitHostPort(peer.Address); err == nil {
			peer.Address = host
		}
		if name, ok := conn.PeerClientName.Load().(string); ok {
			peer.Program = name
		}
		if count > 0 {
			peer.Has = min(float64(stats.RemotePieceCount)/float64(count), 1)
		}
		peers = append(peers, peer)
	}
	slices.SortFunc(peers, func(a, b model.Peer) int {
		return cmp.Or(cmp.Compare(b.Down+b.Up, a.Down+a.Up), cmp.Compare(b.Has, a.Has), cmp.Compare(a.Address, b.Address))
	})
	return peers[:min(len(peers), mostShown)]
}
