package fetch

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

const (
	stallTime      = 30 * time.Second
	MaxConnections = 32
	// With automatic connections, it starts with these and stops growing at most.
	firstConnections = 4
	mostAutomatic    = 16
	// A new connection needs a while to get going. It is not worth it for less.
	firstPart    = 4 << 20
	smallestPart = 1 << 20
	flushEvery   = 200 * time.Millisecond
	measureEvery = 250 * time.Millisecond
	tuneEvery    = 2 * time.Second
	slowTime     = 10 * time.Second
	longestWait  = 16 * time.Second
	longestAsked = 2 * time.Minute
	sureAfter    = 3
)

var (
	// errRefused ends one connection. The others go on and take over its part.
	errRefused = errors.New("the server does not want this many connections")
	errSlow    = errors.New("this connection is much slower than the others")
	// errMore means that all went well, and the part needs another request.
	errMore = errors.New("this was only the first piece of the part")
)

type Options struct {
	URL string
	// Header goes with every request.
	Header http.Header
	// Most is the largest range to ask for at once. Some servers send larger ones
	// slowly. 0 means any.
	Most int64
	// Info, Parts and File continue an earlier run. Leave Parts empty to start.
	Info  Info
	Parts []model.Part
	File  io.WriterAt
	// Open is called when a download starts from the first byte, also when it has
	// to start again. It returns an empty file of the right size.
	Open func(Info) (io.WriterAt, error)
	// Connections is the number the person chose. 0 finds the best one.
	Connections int
	// Known is the number that worked with this server before, or 0.
	Known int
	// Tries in a row without a single byte before giving up.
	Tries   int
	Limiter *Limiter
}

// Transfer downloads one file.
type Transfer struct {
	client  *Client
	options Options
	from    source
	limiter atomic.Pointer[Limiter]
	backoff func(failures int) time.Duration

	mu       sync.Mutex
	info     Info
	file     io.WriterAt
	segments []*segment
	nextID   int
	received int64
	// chosen is the number the person chose, target the number allowed right now.
	chosen, target, workers int
	// settled is true when more connections did not help.
	settled bool
	// accepted is true once the server sent something during this run.
	accepted bool
	// spawn starts missing workers. Nil while there are no parts to work on.
	spawn func()
}

func NewTransfer(client *Client, options Options) *Transfer {
	t := &Transfer{client: client, options: options, from: source{options.URL, options.Header, options.Most}, info: options.Info, file: options.File, chosen: options.Connections}
	t.options.Tries = max(1, options.Tries)
	t.limiter.Store(options.Limiter)
	t.backoff = backoff
	for _, part := range options.Parts {
		t.segments = append(t.segments, &segment{
			id: part.ID, start: part.Start, end: part.Start + part.Length,
			claimed: part.Start + part.Received, written: part.Start + part.Received, measured: part.Start + part.Received,
		})
		t.nextID = max(t.nextID, part.ID+1)
		t.received += part.Received
	}
	return t
}

// Run downloads until the file is complete, the context ends, or it gives up.
func (t *Transfer) Run(ctx context.Context) error {
	watching, stop := context.WithCancel(ctx)
	defer stop()
	go t.watch(watching)

	for restarts := 0; ; restarts++ {
		// Servers behind one address can disagree about the file. One connection
		// from start to end is then the only way that surely fits together.
		err := t.run(ctx, restarts < 2)
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if !errors.Is(err, ErrChanging) || restarts == 3 {
			return err
		}
		t.mu.Lock()
		t.segments, t.received = nil, 0
		t.mu.Unlock()
	}
}

func (t *Transfer) run(ctx context.Context, ranges bool) error {
	var first *connection
	if len(t.segments) == 0 {
		var err error
		if first, err = t.begin(ctx, ranges); err != nil {
			return err
		}
	}
	if !t.info.Resumable {
		return t.stream(ctx, first)
	}
	return t.split(ctx, first)
}

// begin sends the first request, which is already the download, and opens the file.
func (t *Transfer) begin(ctx context.Context, ranges bool) (*connection, error) {
	for failures := 1; ; failures++ {
		var info Info
		first, err := t.client.connect(ctx, func(ctx context.Context) (resp *http.Response, err error) {
			resp, info, err = t.client.open(ctx, t.from, ranges)
			return resp, err
		})
		if err != nil {
			if err := t.rest(ctx, err, failures); err != nil {
				return nil, err
			}
			continue
		}
		file, err := t.options.Open(info)
		if err != nil {
			first.close()
			return nil, &WriteError{err}
		}
		end := info.Size
		if end < 0 {
			end = math.MaxInt64
		}
		t.mu.Lock()
		t.info, t.file, t.accepted = info, file, true
		t.segments = []*segment{{id: t.nextID, end: end, busy: true}}
		t.nextID++
		t.received = 0
		t.mu.Unlock()
		if info.Resumable {
			first.until = t.options.Most
		}
		return first, nil
	}
}

// rest waits before the next try, or returns the error when there is no next try.
func (t *Transfer) rest(ctx context.Context, err error, failures int) error {
	return t.client.rest(ctx, err, failures, t.options.Tries, t.backoff(failures), t.works())
}

func (t *Transfer) works() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.accepted
}

// stream downloads over one connection. After a break it can only start again.
func (t *Transfer) stream(ctx context.Context, conn *connection) error {
	buffer := make([]byte, bufferSize)
	for failures := 1; ; failures++ {
		whole := t.segments[0]
		_, err := t.pump(conn, whole, buffer)
		conn.close()
		if err == nil {
			return nil
		}
		if err := t.rest(ctx, err, failures); err != nil {
			return err
		}
		if conn, err = t.begin(ctx, false); err != nil {
			return err
		}
	}
}
