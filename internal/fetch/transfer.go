package fetch

import (
	"context"
	"errors"
	"io"
	"math"
	"math/rand/v2"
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

// WriteError is a problem with the disk, not with the internet.
type WriteError struct{ Err error }

func (e *WriteError) Error() string { return "could not write the file: " + e.Err.Error() }
func (e *WriteError) Unwrap() error { return e.Err }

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

// segment is a stretch of the file with at most one connection working on it.
type segment struct {
	id         int
	start, end int64
	// claimed is where the next bytes go. A split can only take what is behind it.
	claimed int64
	// written is the end of what is on the disk.
	written int64
	// fresh is when the last bytes arrived.
	fresh    time.Time
	busy     bool
	speed    float64
	measured int64
	slowFor  time.Duration
	conn     *connection
}

func (s *segment) left() int64 { return s.end - s.claimed }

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

func backoff(failures int) time.Duration {
	wait := min(time.Second<<min(failures-1, 10), longestWait)
	return wait/2 + rand.N(wait)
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

// connection is one request and its answer.
type connection struct {
	resp *http.Response
	ctx  context.Context
	end  context.CancelCauseFunc
	// stall ends the connection when nothing arrives for a while.
	stall *time.Timer
	// until is where the answer ends on purpose, before the end of the part. Or 0.
	until int64
}

func (client *Client) connect(ctx context.Context, ask func(context.Context) (*http.Response, error)) (*connection, error) {
	c := &connection{}
	c.ctx, c.end = context.WithCancelCause(ctx)
	resp, err := ask(c.ctx)
	if err != nil {
		c.end(nil)
		return nil, err
	}
	c.resp = resp
	c.stall = time.AfterFunc(client.stall, func() { c.end(ErrStalled) })
	return c, nil
}

func (c *connection) close() {
	c.stall.Stop()
	c.resp.Body.Close()
	c.end(nil)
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

// rest gets works as true when the server has sent something during this run.
func (client *Client) rest(ctx context.Context, err error, failures, tries int, wait time.Duration, works bool) error {
	var status *StatusError
	if errors.As(err, &status) {
		// From a link that just worked, "forbidden" can mean "too many connections".
		if status.lasting() && !works {
			return err
		}
		// Right after a connection of ours ended, the server may still count it.
		// So the first try comes soon, and only the next ones wait as asked.
		if failures > 1 || !works {
			wait = max(wait, min(status.RetryAfter, longestAsked))
		}
	}
	var write *WriteError
	var proxy *ProxyError
	if errors.As(err, &write) || errors.As(err, &proxy) || errors.Is(err, ErrInsecure) || failures >= tries || client.hopeless(err) {
		return err
	}
	select {
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-time.After(wait):
		return nil
	}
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

// split downloads over several connections, each with its own part of the file.
func (t *Transfer) split(parent context.Context, first *connection) error {
	ctx, stop := context.WithCancelCause(parent)
	defer stop(nil)
	idle := make(chan struct{})

	work := func(first *connection) {
		err := t.work(ctx, first)
		if err != nil && !errors.Is(err, errRefused) {
			stop(err)
		}
		t.mu.Lock()
		defer t.mu.Unlock()
		// A refused worker has already left the count, see leave.
		if !errors.Is(err, errRefused) {
			t.workers--
		}
		if t.workers == 0 {
			t.spawn = nil
			close(idle)
		}
	}

	t.mu.Lock()
	t.target = t.chosen
	t.settled = t.chosen > 0
	if t.target == 0 {
		most := firstConnections
		if t.options.Known > 0 {
			most = min(t.options.Known, mostAutomatic)
		}
		t.target = int(min(int64(most), max(1, t.info.Size/firstPart)))
	}
	t.workers = 1
	t.spawn = func() {
		// Every waiting worker needs a part. More than that would leave at once.
		for t.workers < t.target && t.workers > 0 && t.open() > 0 {
			t.workers++
			go work(nil)
		}
	}
	go work(first)
	t.mu.Unlock()

	<-idle
	if parent.Err() == nil && ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return parent.Err()
}

// fill starts workers up to the target. Call it with the lock.
func (t *Transfer) fill() {
	if t.spawn != nil {
		t.spawn()
	}
}

// open is how many more workers would find something to do. Call it with the lock.
func (t *Transfer) open() int {
	count := 0
	for _, s := range t.segments {
		if s.left() > 0 && !s.busy {
			count++
		} else if s.left() >= 2*smallestPart {
			count += int(s.left()/smallestPart) - 1
		}
	}
	// Those that were started but have no part yet.
	busy := 0
	for _, s := range t.segments {
		if s.busy {
			busy++
		}
	}
	return count - (t.workers - busy)
}

// work downloads one part after another until there is nothing left to take.
func (t *Transfer) work(ctx context.Context, first *connection) error {
	buffer := make([]byte, bufferSize)
	for {
		var s *segment
		t.mu.Lock()
		if first != nil {
			s = t.segments[0]
		} else {
			s = t.take()
		}
		t.mu.Unlock()
		if s == nil {
			return nil
		}
		err := t.fetch(ctx, s, first, buffer)
		first = nil
		t.mu.Lock()
		s.busy, s.speed, s.conn = false, 0, nil
		t.mu.Unlock()
		if err != nil {
			return err
		}
	}
}

// take finds the next part: one nobody works on, or else half of the part that
// would finish last. Call it with the lock.
func (t *Transfer) take() *segment {
	if t.workers > t.target {
		return nil
	}
	var last *segment
	average := t.average()
	longest := 0.0
	for _, s := range t.segments {
		if s.left() <= 0 {
			continue
		}
		if !s.busy {
			s.busy = true
			return s
		}
		speed := s.speed
		if speed < average/100 || speed == 0 {
			speed = max(average/100, 1)
		}
		if wait := float64(s.left()) / speed; wait > longest && s.left() >= 2*smallestPart {
			last, longest = s, wait
		}
	}
	if last == nil {
		return nil
	}
	middle := last.claimed + last.left()/2
	half := &segment{id: t.nextID, start: middle, end: last.end, claimed: middle, written: middle, measured: middle, busy: true}
	t.nextID++
	last.end = middle
	t.segments = append(t.segments, half)
	return half
}

func (t *Transfer) average() float64 {
	sum, count := 0.0, 0
	for _, s := range t.segments {
		if s.busy && s.speed > 0 {
			sum += s.speed
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

// fetch downloads one part, with as many tries as it needs.
func (t *Transfer) fetch(ctx context.Context, s *segment, conn *connection, buffer []byte) error {
	for failures := 0; ; {
		var got int64
		var err error
		if conn == nil {
			t.mu.Lock()
			from, to := s.claimed, s.end
			t.mu.Unlock()
			if from >= to {
				return nil
			}
			until := int64(0)
			if most := t.options.Most; most > 0 && to-from > most {
				until, to = from+most, from+most
			}
			conn, err = t.client.connect(ctx, func(ctx context.Context) (*http.Response, error) {
				return t.client.part(ctx, t.from, t.info, from, to)
			})
			if err == nil {
				conn.until = until
			}
		}
		if err == nil {
			t.mu.Lock()
			s.conn, s.slowFor, s.fresh = conn, 0, time.Now()
			t.accepted = true
			// The others start only now, so a server that refuses them has accepted one.
			t.fill()
			t.mu.Unlock()
			got, err = t.pump(conn, s, buffer)
			conn.close()
		}
		conn = nil
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if errors.Is(err, errSlow) {
			continue
		}
		if got > 0 {
			failures = 0
		}
		if errors.Is(err, errMore) {
			continue
		}
		failures++
		if t.leave(s, err, failures) {
			return errRefused
		}
		// An overloaded server can send a page instead of the file. Make sure.
		if errors.Is(err, ErrChanging) && failures >= sureAfter {
			return err
		}
		if err := t.rest(ctx, err, failures); err != nil {
			return err
		}
	}
}

// leave decides whether this connection should end while the others go on. A
// server that limits connections answers the extra ones with an error, drops
// them, or sends something else. The last connection never leaves.
func (t *Transfer) leave(s *segment, err error, failures int) bool {
	var status *StatusError
	refused := errors.As(err, &status) && (status.busy() || status.lasting()) || errors.Is(err, ErrChanging)
	if !refused && failures < 2 {
		return false
	}
	var write *WriteError
	if errors.As(err, &write) {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	others := false
	for _, other := range t.segments {
		others = others || other != s && other.busy && time.Since(other.fresh) < time.Second
	}
	if !others || t.workers < 2 {
		return false
	}
	// Leaves the count under the same lock, so the last two cannot both go.
	t.workers--
	t.target = max(1, min(t.target, t.workers))
	t.settled = true
	s.busy, s.speed, s.conn = false, 0, nil
	return true
}

// pump copies from the connection to the file until the part is complete.
func (t *Transfer) pump(conn *connection, s *segment, buffer []byte) (got int64, err error) {
	filled := 0
	flushed := time.Now()
	for {
		limiter := t.limiter.Load()
		room := min(len(buffer)-filled, limiter.chunk())
		conn.stall.Reset(t.client.stall)
		count, readErr := conn.resp.Body.Read(buffer[filled : filled+room])
		conn.stall.Stop()
		filled += count
		got += int64(count)

		if filled == len(buffer) || readErr != nil || time.Since(flushed) > flushEvery {
			full, err := t.write(s, buffer[:filled])
			if err != nil {
				return got, err
			}
			filled, flushed = 0, time.Now()
			if full {
				return got, nil
			}
		}
		if readErr != nil {
			if cause := context.Cause(conn.ctx); cause != nil {
				return got, cause
			}
			if readErr != io.EOF {
				return got, readErr
			}
			if t.info.Size < 0 {
				return got, nil
			}
			if conn.until > 0 && t.reached(s, conn.until) {
				return got, errMore
			}
			return got, io.ErrUnexpectedEOF
		}
		limiter.wait(conn.ctx, count)
	}
}

func (t *Transfer) reached(s *segment, end int64) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return s.claimed >= end
}

// write saves the bytes that still belong to the part, and tells whether it is complete.
func (t *Transfer) write(s *segment, bytes []byte) (full bool, err error) {
	t.mu.Lock()
	at := s.claimed
	bytes = bytes[:min(int64(len(bytes)), s.left())]
	s.claimed += int64(len(bytes))
	t.mu.Unlock()

	if len(bytes) > 0 {
		if _, err := t.file.WriteAt(bytes, at); err != nil {
			t.mu.Lock()
			s.claimed = at
			t.mu.Unlock()
			return false, &WriteError{err}
		}
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	s.written += int64(len(bytes))
	s.fresh = time.Now()
	t.received += int64(len(bytes))
	return s.left() <= 0, nil
}

// watch measures speeds, replaces slow connections, and finds the best number.
func (t *Transfer) watch(ctx context.Context) {
	ticker := time.NewTicker(measureEvery)
	defer ticker.Stop()
	last, tuned := time.Now(), time.Now()
	var before int64
	best := 0.0
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			t.mu.Lock()
			t.measure(now.Sub(last))
			last = now
			if passed := now.Sub(tuned); passed >= tuneEvery {
				speed := float64(t.received-before) / passed.Seconds()
				tuned, before = now, t.received
				t.tune(speed, &best)
			}
			t.mu.Unlock()
		}
	}
}

func (t *Transfer) measure(passed time.Duration) {
	limited := !t.limiter.Load().unlimited()
	average, busy := t.average(), 0
	for _, s := range t.segments {
		if s.busy {
			busy++
		}
	}
	for _, s := range t.segments {
		now := float64(s.written-s.measured) / passed.Seconds()
		s.measured = s.written
		if !s.busy {
			s.speed = 0
			continue
		}
		if s.speed == 0 {
			s.speed = now
		} else {
			s.speed += (now - s.speed) * 0.3
		}
		if limited || busy < 3 || s.speed > average/5 || s.conn == nil {
			s.slowFor = 0
			continue
		}
		if s.slowFor += passed; s.slowFor >= slowTime {
			s.slowFor = 0
			s.conn.end(errSlow)
		}
	}
}

// tune adds connections for as long as they make the whole download faster.
func (t *Transfer) tune(speed float64, best *float64) {
	if t.settled || speed == 0 || t.spawn == nil || !t.limiter.Load().unlimited() {
		return
	}
	if speed < *best*1.1 || t.target >= mostAutomatic {
		t.settled = true
		return
	}
	*best = speed
	t.target = min(t.target+2, mostAutomatic)
	t.fill()
}

// SetLimiter moves the download to another speed limit.
func (t *Transfer) SetLimiter(limiter *Limiter) { t.limiter.Store(limiter) }

// SetConnections changes the number while it runs. Extra connections finish
// their part first.
func (t *Transfer) SetConnections(count int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.chosen, t.settled = count, count > 0
	if count > 0 {
		t.target = count
	}
	t.fill()
}

// Progress is a picture of a running download.
type Progress struct {
	Info     Info
	Received int64
	Speed    float64
	Parts    []model.Part
	// Connections that turned out best, for the next download from this server.
	Connections int
}

func (t *Transfer) Progress() Progress {
	t.mu.Lock()
	defer t.mu.Unlock()
	p := Progress{Info: t.info, Received: t.received, Connections: t.target, Parts: []model.Part{}}
	for _, s := range t.segments {
		p.Speed += s.speed
		if !t.info.Resumable {
			continue
		}
		p.Parts = append(p.Parts, model.Part{
			ID: s.id, Start: s.start, Length: s.end - s.start, Received: s.written - s.start, Speed: s.speed,
		})
	}
	return p
}
