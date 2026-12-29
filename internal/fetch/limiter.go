package fetch

import (
	"context"

	"golang.org/x/time/rate"
)

const bufferSize = 256 << 10

// Limiter is a speed limit that one or many downloads share. Safe to change
// while they run.
type Limiter struct{ bucket *rate.Limiter }

// NewLimiter takes bytes per second. 0 means no limit.
func NewLimiter(bytesPerSecond int64) *Limiter {
	l := &Limiter{rate.NewLimiter(rate.Inf, 0)}
	l.Set(bytesPerSecond)
	return l
}

func (l *Limiter) Set(bytesPerSecond int64) {
	if bytesPerSecond <= 0 {
		l.bucket.SetLimit(rate.Inf)
		return
	}
	// A tenth of a second at a time keeps the speed even and a change quick.
	l.bucket.SetBurst(int(max(bytesPerSecond/10, 1<<10)))
	l.bucket.SetLimit(rate.Limit(bytesPerSecond))
}

// Bucket is for a library that asks for its share by itself.
func (l *Limiter) Bucket() *rate.Limiter { return l.bucket }

func (l *Limiter) unlimited() bool { return l.bucket.Limit() == rate.Inf }

// chunk is how much to read at once.
func (l *Limiter) chunk() int {
	if l.unlimited() {
		return bufferSize
	}
	return max(1, min(l.bucket.Burst(), bufferSize))
}

// wait pays for bytes that were read.
func (l *Limiter) wait(ctx context.Context, bytes int) {
	for bytes > 0 && !l.unlimited() && ctx.Err() == nil {
		step := max(1, min(bytes, l.bucket.Burst()))
		if l.bucket.WaitN(ctx, step) == nil {
			bytes -= step
		}
	}
}
