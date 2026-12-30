package fetch

import (
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLimits(t *testing.T) {
	t.Parallel()
	data := content(12, 2*megabyte)
	limiter := NewLimiter(2 * megabyte)
	r, _ := start(t, func(w http.ResponseWriter, r *http.Request) { file(w, r, data) },
		func(o *Options) { o.Connections, o.Limiter = 4, limiter })
	began := time.Now()
	r.expect(t, data)
	if took := time.Since(began); took < 700*time.Millisecond || took > 2*time.Second {
		t.Errorf("2 MB at 2 MB/s took %v", took)
	}
}

func TestLimitChangesAtOnce(t *testing.T) {
	t.Parallel()
	data := content(13, 8*megabyte)
	limiter := NewLimiter(100 << 10)
	r, _ := start(t, func(w http.ResponseWriter, r *http.Request) { file(w, r, data) },
		func(o *Options) { o.Connections, o.Limiter = 4, limiter })
	time.AfterFunc(300*time.Millisecond, func() { r.SetLimiter(NewLimiter(0)) })
	began := time.Now()
	r.expect(t, data)
	if took := time.Since(began); took > 3*time.Second {
		t.Errorf("took %v", took)
	}
}

func TestAutomaticConnectionsGrow(t *testing.T) {
	t.Parallel()
	data := content(14, 60*megabyte)
	var open, most atomic.Int32
	r, _ := start(t, func(w http.ResponseWriter, r *http.Request) {
		defer open.Add(-1)
		if now := open.Add(1); now > most.Load() {
			most.Store(now)
		}
		file(slowly{w, 2 * megabyte}, r, data)
	}, nil)
	r.expect(t, data)
	if most.Load() < 8 {
		t.Errorf("a server with a limit for each connection got only %d", most.Load())
	}
}

func TestFasterThanOneConnection(t *testing.T) {
	t.Parallel()
	data := content(15, 12*megabyte)
	var lock sync.Mutex
	took := map[int]time.Duration{}
	for _, connections := range []int{1, 6} {
		r, _ := start(t, func(w http.ResponseWriter, r *http.Request) { file(slowly{w, 6 * megabyte}, r, data) },
			func(o *Options) { o.Connections = connections })
		began := time.Now()
		r.expect(t, data)
		lock.Lock()
		took[connections] = time.Since(began)
		lock.Unlock()
	}
	if took[6]*3 > took[1] {
		t.Errorf("1 connection took %v, 6 took %v", took[1], took[6])
	}
}
