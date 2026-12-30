package engine

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// inspecting replaces the check for one test, so such tests cannot run at the same time as others.
func inspecting(t *testing.T, check func(context.Context, string, string) model.Security) {
	old := inspect
	inspect = check
	t.Cleanup(func() { inspect = old })
}

var bad = model.Security{Rating: model.Bad, Title: "Threat found", Detail: "It is dangerous."}

func TestSecurityCheck(t *testing.T) {
	paths, answers := make(chan string, 9), make(chan model.Security)
	inspecting(t, func(ctx context.Context, path, _ string) model.Security {
		paths <- path
		select {
		case answer := <-answers:
			return answer
		case <-ctx.Done():
			// What a check says that was interrupted must not count.
			return model.Security{Rating: model.Good}
		}
	})
	f := setup(t, serve(t, megabyte, 0))
	scanning := func(id string) func() bool {
		return func() bool { return f.get(id).Step == model.Scanning }
	}
	id := f.add("/1.bin")[0]
	f.until("it is checked", scanning(id))
	if d := f.get(id); d.Status != model.Finished || d.Security == nil || d.Security.Rating != "" {
		t.Errorf("during the check: %+v", d)
	}
	if _, err := f.Openable(id); err == nil {
		t.Error("it can be opened during the check")
	}
	if len(f.ended) != 0 {
		t.Error("it was announced before the check was over")
	}

	// It is checked again where it is now.
	first := <-paths
	f.check(f.Edit([]string{id}, Changes{Name: new("other.bin")}))
	answers <- model.Security{Rating: model.Good}
	if second := <-paths; second == first || filepath.Base(second) != "other.bin" {
		t.Errorf("it checked %s and %s", first, second)
	}

	// Cosmic closes in the middle of it.
	f.check(f.Close())
	f.open()
	<-paths
	f.until("it is checked after a restart", scanning(id))
	answers <- bad
	if d := <-f.ended; d.ID != id || d.Step != "" || d.Security == nil || *d.Security != bad {
		t.Errorf("after the check: %+v", d)
	}
	if _, err := f.Openable(id); err == nil || err.Error() != bad.Detail {
		t.Errorf("opening it says %v", err)
	}
	if _, err := f.Path(id); err != nil {
		t.Error(err)
	}
	f.check(f.Close())
	f.open()
	if d := f.get(id); d.Security == nil || *d.Security != bad || d.Step != "" {
		t.Errorf("after a restart: %+v", d)
	}

	// It can be removed at any time.
	id = f.add("/2.bin")[0]
	<-paths
	f.check(f.Remove([]string{id}, true))
	answers <- model.Security{Rating: model.Good}

	f.set(`{"securityCheck": false}`)
	id = f.add("/3.bin")[0]
	if d := <-f.ended; d.ID != id || d.Security != nil {
		t.Errorf("without the check: %+v", d)
	}
	if _, err := f.Openable(id); err != nil {
		t.Error(err)
	}
	if len(paths) != 0 {
		t.Error("it was checked anyway")
	}
}

func TestSleepWaitsForTheCheck(t *testing.T) {
	answer := make(chan struct{})
	inspecting(t, func(context.Context, string, string) model.Security {
		<-answer
		return model.Security{Rating: model.Good}
	})
	f := setup(t, serve(t, megabyte, 0))
	id := f.add("/1.bin")[0]
	f.check(f.SetWhenDone(model.SleepWhenDone))
	f.until("it is checked", func() bool { return f.get(id).Step == model.Scanning })
	time.Sleep(100 * time.Millisecond)
	if f.State().WhenDone.At != nil {
		t.Error("the computer would sleep during the check")
	}
	close(answer)
	f.until("the last minute began", func() bool { return f.State().WhenDone.At != nil })
	f.check(f.SetWhenDone(""))
}
