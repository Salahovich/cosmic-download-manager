package fetch

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"
)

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
