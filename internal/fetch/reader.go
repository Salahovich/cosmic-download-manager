package fetch

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"
)

const (
	// The end of a ZIP file tells what is in it. For most, this much is all of that.
	firstRead = 128 << 10
	// Elsewhere it begins with little, and takes more each time that somebody
	// reads on from there, or nearly from there.
	leastRead = 32 << 10
	nearby    = 64 << 10
	nextRead  = 1 << 20
	mostRead  = 64 << 20
	readTries = 3
)

// Reader reads small pieces of a file on a server, and remembers them.
type Reader struct {
	ctx    context.Context
	client *Client
	link   string
	info   Info
	blocks []block
	read   int64
}

type block struct {
	at    int64
	bytes []byte
}

// NewReader needs the answer of Inspect for the same link.
func (c *Client) NewReader(ctx context.Context, link string, info Info) *Reader {
	return &Reader{ctx: ctx, client: c, link: link, info: info}
}

func (r *Reader) ReadAt(p []byte, at int64) (int, error) {
	done := 0
	for done < len(p) {
		if at >= r.info.Size {
			return done, io.EOF
		}
		found := false
		for _, b := range r.blocks {
			if at >= b.at && at < b.at+int64(len(b.bytes)) {
				count := copy(p[done:], b.bytes[at-b.at:])
				done, at, found = done+count, at+int64(count), true
				break
			}
		}
		if found {
			continue
		}
		if err := r.load(at, int64(len(p)-done)); err != nil {
			return done, err
		}
	}
	return done, nil
}

func (r *Reader) load(at, wanted int64) error {
	more := int64(leastRead)
	for _, b := range r.blocks {
		gap := at - b.at - int64(len(b.bytes))
		// Whoever jumps gets little again before that costs too much.
		if gap == 0 || gap > 0 && gap < nearby && r.read < mostRead/2 {
			more = min(max(2*int64(len(b.bytes)), leastRead), nextRead)
		}
	}
	end := min(at+max(wanted, more), r.info.Size)
	if r.blocks == nil && r.info.Size-at <= firstRead {
		at = max(r.info.Size-firstRead, 0)
	}
	for _, b := range r.blocks {
		if b.at > at {
			end = min(end, b.at)
		}
	}
	if r.read += end - at; r.read > mostRead {
		return errors.New("too much to read")
	}
	var err error
	for try := range readTries {
		if try > 0 {
			select {
			case <-r.ctx.Done():
				return context.Cause(r.ctx)
			case <-time.After(time.Second / 2 << try):
			}
		}
		var bytes []byte
		if bytes, err = r.fetch(at, end); err == nil {
			r.blocks = append(r.blocks, block{at, bytes})
			return nil
		}
		var status *StatusError
		if r.ctx.Err() != nil || errors.Is(err, ErrChanging) || errors.As(err, &status) && status.lasting() {
			return err
		}
	}
	return err
}

func (r *Reader) fetch(at, end int64) ([]byte, error) {
	conn, err := r.client.connect(r.ctx, func(ctx context.Context) (*http.Response, error) {
		return r.client.part(ctx, source{link: r.link}, r.info, at, end)
	})
	if err != nil {
		return nil, err
	}
	defer conn.close()
	bytes := make([]byte, end-at)
	_, err = io.ReadFull(conn.resp.Body, bytes)
	return bytes, err
}

// Page reads a web page, and where it finally came from. For anything else than
// a page the text is nil, and only the info is known. At most so many bytes are read.
func (c *Client) Page(ctx context.Context, link string, most int64) (text []byte, from string, info Info, err error) {
	conn, err := c.connect(ctx, func(ctx context.Context) (resp *http.Response, err error) {
		resp, err = c.get(ctx, source{link: link}, "", "")
		if err != nil {
			return nil, err
		}
		if resp, info, err = whole(resp, link); err == nil {
			from = resp.Request.URL.String()
		}
		return resp, err
	})
	if err != nil {
		return nil, "", info, err
	}
	defer conn.close()
	if info.ContentType != "text/html" && info.ContentType != "application/xhtml+xml" {
		return nil, from, info, nil
	}
	text, err = io.ReadAll(io.LimitReader(conn.resp.Body, most))
	return text, from, info, err
}
