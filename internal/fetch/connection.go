package fetch

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"time"
)

func backoff(failures int) time.Duration {
	wait := min(time.Second<<min(failures-1, 10), longestWait)
	return wait/2 + rand.N(wait)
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
