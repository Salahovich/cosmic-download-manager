package engine

import (
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/network"
)

// Only tests change these.
var (
	// lookEvery is how often Cosmic looks whether the internet is back.
	lookEvery = 2 * time.Second
	// tryAnyway is for a Windows that is wrong about the internet.
	tryAnyway = 30 * time.Second
	// awakeOffline is how long the computer stays awake for an internet that does not come back.
	awakeOffline = 30 * time.Minute
)

// outage is the time without the internet.
type outage struct {
	// known tells whether there is no internet. Tests replace it.
	known func() bool
	// local tells which hosts are reached without the internet.
	local func(host string) bool
	// since is zero while all is well.
	since time.Time
	tried time.Time
	// began does not change when a try in between fails, too.
	began time.Time
}

func (o *outage) on() bool { return !o.since.IsZero() }

// cutOff tells whether a download broke because there is no internet at all. It
// then waits instead of failing. Call it with the lock.
func (e *Engine) cutOff(err error, link string) bool {
	if !fetch.Unreachable(err) || e.outage.local(hostOf(link)) || !e.outage.known() {
		return false
	}
	now := time.Now()
	e.outage.tried = now
	if e.outage.began.IsZero() {
		e.outage.began = now
	}
	if !e.outage.on() {
		e.outage.since = now
		time.AfterFunc(lookEvery, e.lookForInternet)
	}
	return true
}

// lookForInternet runs again and again until downloads can go on.
func (e *Engine) lookForInternet() {
	offline := e.outage.known()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closing || !e.outage.on() {
		return
	}
	if offline && time.Since(e.outage.tried) < tryAnyway {
		// The loop may have to let the computer sleep.
		e.nudge()
		time.AfterFunc(lookEvery, e.lookForInternet)
		return
	}
	e.outage.since = time.Time{}
	if !offline {
		e.outage.began = time.Time{}
	}
	e.schedule()
}

// blocked tells whether a waiting download has to wait for the internet. Call it with the lock.
func (e *Engine) blocked(d *model.Download) bool {
	return e.outage.on() && !e.outage.local(hostOf(d.URL))
}

// Proxy returns the proxy for a request, or nil, as the settings are now.
func (e *Engine) Proxy(request *http.Request) (*url.URL, error) {
	return proxyOf(e.Settings()).For(request)
}

func proxyOf(s model.Settings) network.Proxy {
	return network.Proxy{Mode: s.Proxy, Address: s.ProxyAddress, User: s.ProxyUser, Password: s.ProxyPassword}
}

// wantsAwake tells whether the computer should not go to sleep now. Call it with the lock.
func (e *Engine) wantsAwake() bool {
	if e.whenDone.At != nil {
		return true
	}
	if !e.settings.KeepAwake {
		return false
	}
	if !e.outage.began.IsZero() {
		return time.Since(e.outage.began) < awakeOffline
	}
	for _, j := range e.jobs {
		// A torrent can wait for days until somebody has it.
		if j.torrent == nil || time.Since(j.moved) < awakeOffline {
			return true
		}
	}
	return false
}

// stayAwake tells the computer when that changes. Only the loop calls it.
func (e *Engine) stayAwake() {
	e.mu.Lock()
	wanted := e.wantsAwake() && !e.closing
	changed := wanted != e.awake
	e.awake = wanted
	e.mu.Unlock()
	if changed && e.events.Busy != nil {
		log.Println("the computer stays awake:", wanted)
		e.events.Busy(wanted)
	}
}
