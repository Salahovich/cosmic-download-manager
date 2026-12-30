package fetch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// automaticPieces is how many pieces to fetch at once when the person did not choose.
const automaticPieces = 8

type PiecesOptions struct {
	Pieces []Piece
	Header http.Header
	// File gets the pieces one after another.
	File io.WriterAt
	// Done and Bytes continue an earlier run: so many pieces, so long together.
	Done  int
	Bytes int64
	// Connections is the number the person chose. 0 leaves it to Cosmic.
	Connections int
	// Tries in a row without a single byte before giving up.
	Tries   int
	Limiter *Limiter
}

// Pieces downloads a stream that comes in many small files. They are fetched at
// the same time, wait in memory, and are written in their order.
type Pieces struct {
	client  *Client
	options PiecesOptions
	limiter atomic.Pointer[Limiter]
	backoff func(failures int) time.Duration
	nudge   chan struct{}

	mu sync.Mutex
	// waiting holds the pieces between done and next.
	waiting    map[int]*piece
	done, next int
	bytes      int64
	// seconds of video in the written pieces, and in all.
	seconds, all float64
	target       int
	accepted     bool
	failed       error
}

type piece struct {
	data []byte
	// size is 0 until the server says.
	size, got, measured int64
	speed               float64
	ready               bool
}

func NewPieces(client *Client, options PiecesOptions) *Pieces {
	p := &Pieces{
		client: client, options: options, backoff: backoff, nudge: make(chan struct{}, 1),
		waiting: map[int]*piece{}, done: options.Done, next: options.Done, bytes: options.Bytes,
	}
	p.options.Tries = max(1, options.Tries)
	p.limiter.Store(options.Limiter)
	p.choose(options.Connections)
	for index, one := range options.Pieces {
		p.all += one.Seconds
		if index < p.done {
			p.seconds += one.Seconds
		}
	}
	return p
}

func (p *Pieces) choose(count int) {
	if count == 0 {
		count = automaticPieces
	}
	p.target = min(count, MaxConnections)
}

func (p *Pieces) wake() {
	select {
	case p.nudge <- struct{}{}:
	default:
	}
}

// Run downloads until all pieces are written, the context ends, or it gives up.
func (p *Pieces) Run(parent context.Context) error {
	ctx, stop := context.WithCancel(parent)
	var running sync.WaitGroup
	defer running.Wait()
	defer stop()
	ticker := time.NewTicker(measureEvery)
	defer ticker.Stop()
	last := time.Now()
	for {
		p.mu.Lock()
		if p.failed != nil {
			defer p.mu.Unlock()
			return p.failed
		}
		busy := 0
		for _, one := range p.waiting {
			if !one.ready {
				busy++
			}
		}
		// Fetching far ahead of a slow piece would only fill the memory.
		most := p.target
		if !p.accepted {
			most = 1
		}
		for ; busy < most && p.next < len(p.options.Pieces) && p.next-p.done < 2*p.target; busy++ {
			one := &piece{}
			index := p.next
			p.waiting[index] = one
			p.next++
			running.Go(func() { p.load(ctx, one, p.options.Pieces[index]) })
		}
		first := p.waiting[p.done]
		if first != nil && !first.ready {
			first = nil
		}
		at, complete := p.bytes, p.done == len(p.options.Pieces)
		p.mu.Unlock()

		if complete {
			return nil
		}
		if first != nil {
			if _, err := p.options.File.WriteAt(first.data, at); err != nil {
				return &WriteError{err}
			}
			p.mu.Lock()
			delete(p.waiting, p.done)
			p.seconds += p.options.Pieces[p.done].Seconds
			p.bytes += int64(len(first.data))
			p.done++
			p.mu.Unlock()
			continue
		}
		select {
		case <-parent.Done():
			return context.Cause(parent)
		case <-p.nudge:
		case now := <-ticker.C:
			p.measure(now.Sub(last))
			last = now
		}
	}
}

// load fetches one piece, with as many tries as it needs.
func (p *Pieces) load(ctx context.Context, one *piece, from Piece) {
	defer p.wake()
	for failures := 1; ; failures++ {
		data, err := p.fetch(ctx, one, from)
		if err == nil {
			p.mu.Lock()
			one.data, one.got, one.size, one.ready, one.speed = data, int64(len(data)), int64(len(data)), true, 0
			p.mu.Unlock()
			return
		}
		if ctx.Err() != nil {
			return
		}
		p.mu.Lock()
		works := p.accepted
		p.mu.Unlock()
		if err := p.client.rest(ctx, err, failures, p.options.Tries, p.backoff(failures), works); err != nil {
			p.mu.Lock()
			if p.failed == nil {
				p.failed = err
			}
			p.mu.Unlock()
			return
		}
	}
}

func (p *Pieces) fetch(ctx context.Context, one *piece, from Piece) ([]byte, error) {
	wanted := ""
	if from.Length > 0 {
		wanted = fmt.Sprintf("bytes=%d-%d", from.Start, from.Start+from.Length-1)
	}
	conn, err := p.client.connect(ctx, func(ctx context.Context) (*http.Response, error) {
		return p.client.get(ctx, source{link: from.URL, header: p.options.Header}, wanted, "")
	})
	if err != nil {
		return nil, err
	}
	defer conn.close()
	resp := conn.resp
	size := resp.ContentLength
	switch {
	case resp.StatusCode == http.StatusOK && wanted == "":
	case resp.StatusCode == http.StatusPartialContent && wanted != "":
		if start, _, ok := contentRange(resp); ok && start != from.Start || size >= 0 && size != from.Length {
			return nil, ErrChanging
		}
	case resp.StatusCode == http.StatusOK:
		return nil, errors.New("the server ignores ranges")
	default:
		return nil, statusError(resp)
	}
	if size > longestPiece {
		return nil, errors.New("a piece of the stream is too large")
	}
	p.mu.Lock()
	one.got, one.measured, one.size = 0, 0, max(size, 0)
	if !p.accepted {
		p.accepted = true
		p.wake()
	}
	p.mu.Unlock()

	var data bytes.Buffer
	if size > 0 {
		data.Grow(int(size) + bytes.MinRead)
	}
	for {
		limiter := p.limiter.Load()
		conn.stall.Reset(p.client.stall)
		count, err := io.CopyN(&data, resp.Body, int64(min(limiter.chunk(), readAtOnce)))
		conn.stall.Stop()
		p.mu.Lock()
		one.got += count
		p.mu.Unlock()
		if err == io.EOF {
			break
		}
		if err != nil {
			if cause := context.Cause(conn.ctx); cause != nil {
				return nil, cause
			}
			return nil, err
		}
		if data.Len() > longestPiece {
			return nil, errors.New("a piece of the stream is too large")
		}
		limiter.wait(conn.ctx, int(count))
	}
	if size >= 0 && int64(data.Len()) != size {
		return nil, io.ErrUnexpectedEOF
	}
	if from.Key != nil {
		return unlock(data.Bytes(), from.Key, from.IV)
	}
	return data.Bytes(), nil
}

const (
	longestPiece = 512 << 20
	readAtOnce   = 64 << 10
)
