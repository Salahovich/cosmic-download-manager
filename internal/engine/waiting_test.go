package engine

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

func soon(wait time.Duration) *int64 { return new(time.Now().Add(wait).UnixMilli()) }

func TestSnoozeStartsAtItsTime(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, megabyte, 0))
	at := soon(700 * time.Millisecond)
	f.check(f.Add([]model.NewDownload{{URL: f.site.URL + "/1.bin", StartAt: at}}, ""))
	id := f.State().Downloads[0].ID
	time.Sleep(300 * time.Millisecond)
	if d := f.get(id); d.Status != model.Queued || d.StartAt == nil || f.site.requests.Load() != 0 {
		t.Fatalf("it did not wait: %+v", d)
	}
	f.is(id, model.Finished)
	if time.Now().UnixMilli() < *at {
		t.Error("it started too early")
	}
	f.right(id)
	if f.get(id).StartAt != nil {
		t.Error("it still has a time")
	}
}

func TestSnoozeARunningOneAndRestart(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 12*megabyte, 3*megabyte))
	id := f.add("/1.bin")[0]
	f.partly(id)
	if f.Snooze([]string{id}, time.Now().UnixMilli()-1) == nil {
		t.Error("it took a time that has passed")
	}
	f.check(f.Snooze([]string{id}, *soon(time.Hour)))
	f.until("the job ended", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.jobs) == 0 })
	if d := f.get(id); d.Status != model.Queued || d.Received == 0 || d.Speed != 0 {
		t.Errorf("snoozed: %+v", d)
	}

	f.check(f.Close())
	f.open()
	if d := f.get(id); d.Status != model.Queued || d.StartAt == nil {
		t.Errorf("after a restart: %+v", d)
	}
	f.check(f.StartNow([]string{id}))
	f.is(id, model.Finished)
	f.right(id)
}

func TestMissedTimeStartsWithCosmic(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, megabyte, 0))
	id := f.add("/1.bin")[0]
	f.is(id, model.Finished)
	f.check(f.Add([]model.NewDownload{{URL: f.site.URL + "/2.bin", StartAt: soon(400 * time.Millisecond)}}, ""))
	id = f.State().Downloads[1].ID
	f.check(f.Close())
	time.Sleep(500 * time.Millisecond)
	f.open()
	f.is(id, model.Finished)
}

func TestPauseForgetsTheTime(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, megabyte, 0))
	f.check(f.Add([]model.NewDownload{{URL: f.site.URL + "/1.bin", StartAt: soon(300 * time.Millisecond)}}, ""))
	id := f.State().Downloads[0].ID
	f.check(f.Pause([]string{id}))
	time.Sleep(500 * time.Millisecond)
	if d := f.get(id); d.Status != model.Paused || d.StartAt != nil {
		t.Errorf("paused: %+v", d)
	}
}

func TestSnoozedGoesFirst(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 2*megabyte, 4*megabyte))
	f.check(f.UpdateSettings(map[string]json.RawMessage{"simultaneous": json.RawMessage("1")}))
	f.add("/1.bin", "/2.bin", "/3.bin")
	f.check(f.Add([]model.NewDownload{{URL: f.site.URL + "/4.bin", StartAt: soon(50 * time.Millisecond)}}, ""))
	last := f.State().Downloads[3].ID
	f.is(last, model.Active)
	if d := f.State().Downloads[1]; d.Status != model.Queued {
		t.Errorf("it was not the next one: %+v", d)
	}
}

func TestOneByOne(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, megabyte, 2*megabyte))
	first := f.add("/1.bin")[0]
	entries := []model.NewDownload{}
	for _, path := range []string{"/2.bin", "/3.bin", "/4.bin"} {
		entries = append(entries, model.NewDownload{URL: f.site.URL + path, OneByOne: true})
	}
	f.check(f.Add(entries, ""))
	most, early := 0, false
	f.until("all finished", func() bool {
		active, done := 0, 0
		list := f.State().Downloads
		for _, d := range list {
			switch d.Status {
			case model.Active:
				active++
			case model.Finished:
				done++
			}
		}
		early = early || list[1].Status == model.Active && list[0].ID == first && list[0].Status != model.Finished
		most = max(most, active)
		return done == 4
	})
	if most != 1 || early {
		t.Errorf("%d ran at once, before its turn: %v", most, early)
	}
}

func TestStartNowLeavesTheQueue(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 8*megabyte, 2*megabyte))
	f.partly(f.add("/1.bin")[0])
	f.check(f.Add([]model.NewDownload{{URL: f.site.URL + "/2.bin", OneByOne: true}}, ""))
	id := f.State().Downloads[1].ID
	if d := f.get(id); d.Status != model.Queued {
		t.Errorf("it did not wait: %+v", d)
	}
	f.check(f.Add([]model.NewDownload{{URL: f.site.URL + "/3.bin", OneByOne: true}}, ""))
	other := f.State().Downloads[2].ID
	f.check(f.StartNow([]string{id, other}))
	if a, b := f.get(id), f.get(other); a.Status != model.Queued || b.Status != model.Queued {
		t.Errorf("several did not keep their order: %+v %+v", a, b)
	}
	f.check(f.StartNow([]string{id}))
	f.is(id, model.Active)
}
