package engine

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

func TestSpeedModesSwitchAndPersist(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, megabyte, 0))
	s := f.Settings()
	if s.SpeedMode != model.SpeedUnlimited || s.SpeedLimit != 0 ||
		s.SlowSpeed != model.DefaultSlowSpeed || s.ModerateSpeed != model.DefaultModerateSpeed {
		t.Fatalf("defaults: %+v", s)
	}

	f.check(f.UpdateSettings(map[string]json.RawMessage{"speedMode": json.RawMessage(`"slow"`)}))
	if s := f.Settings(); s.SpeedMode != model.SpeedSlow || s.SpeedLimit != model.DefaultSlowSpeed {
		t.Fatalf("slow mode: %+v", s)
	}

	f.check(f.UpdateSettings(map[string]json.RawMessage{"slowSpeed": json.RawMessage("2097152")}))
	if s := f.Settings(); s.SpeedLimit != 2*megabyte || s.SlowSpeed != 2*megabyte {
		t.Fatalf("updated slow speed: %+v", s)
	}

	// Updating moderateSpeed while in slow mode saves it without changing active limit.
	f.check(f.UpdateSettings(map[string]json.RawMessage{"moderateSpeed": json.RawMessage("8388608")}))
	if s := f.Settings(); s.SpeedMode != model.SpeedSlow || s.SpeedLimit != 2*megabyte || s.ModerateSpeed != 8*megabyte {
		t.Fatalf("inactive preset edit: %+v", s)
	}

	f.check(f.UpdateSettings(map[string]json.RawMessage{"speedMode": json.RawMessage(`"moderate"`)}))
	if s := f.Settings(); s.SpeedMode != model.SpeedModerate || s.SpeedLimit != 8*megabyte {
		t.Fatalf("moderate mode: %+v", s)
	}

	// Persists across restart.
	f.check(f.Close())
	f.open()
	if s := f.Settings(); s.SpeedMode != model.SpeedModerate || s.SpeedLimit != 8*megabyte || s.SlowSpeed != 2*megabyte {
		t.Fatalf("after restart: %+v", s)
	}

	f.check(f.UpdateSettings(map[string]json.RawMessage{"speedMode": json.RawMessage(`"unlimited"`)}))
	if s := f.Settings(); s.SpeedMode != model.SpeedUnlimited || s.SpeedLimit != 0 {
		t.Fatalf("unlimited mode: %+v", s)
	}
}

func TestSpeedModeLiveThrottling(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 40*megabyte, 0))
	f.check(f.UpdateSettings(map[string]json.RawMessage{
		"slowSpeed":     json.RawMessage("524288"),  // 0.5 MB/s
		"moderateSpeed": json.RawMessage("3145728"), // 3 MB/s
		"speedMode":     json.RawMessage(`"slow"`),
	}))
	ids := f.add("/a.bin", "/b.bin")
	time.Sleep(1500 * time.Millisecond)
	slowBytes := f.get(ids[0]).Received + f.get(ids[1]).Received
	if slowBytes < 300*1024 || slowBytes > 1400*1024 {
		t.Fatalf("slow mode received %d bytes across two downloads", slowBytes)
	}

	// Switch live to moderate: throughput should jump cleanly without restarting transfers.
	f.check(f.UpdateSettings(map[string]json.RawMessage{"speedMode": json.RawMessage(`"moderate"`)}))
	beforeMod := f.get(ids[0]).Received + f.get(ids[1]).Received
	time.Sleep(1500 * time.Millisecond)
	modBytes := (f.get(ids[0]).Received + f.get(ids[1]).Received) - beforeMod
	if modBytes < 2*megabyte || modBytes > 7*megabyte {
		t.Fatalf("moderate mode delta %d bytes", modBytes)
	}

	// Switch live to unlimited: both downloads should finish quickly.
	f.check(f.UpdateSettings(map[string]json.RawMessage{"speedMode": json.RawMessage(`"unlimited"`)}))
	f.is(ids[0], model.Finished)
	f.is(ids[1], model.Finished)
}

func TestLegacySpeedLimitMigration(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, megabyte, 0))
	legacy := model.DefaultSettings(f.folder)
	legacy.SpeedMode = model.SpeedUnlimited
	legacy.SpeedLimit = 3 * megabyte
	f.check(f.store.SaveSettings(legacy))
	f.check(f.Close())
	f.open()
	s := f.Settings()
	if s.SpeedMode != model.SpeedModerate || s.ModerateSpeed != 3*megabyte || s.SpeedLimit != 3*megabyte {
		t.Fatalf("migrated settings: %+v", s)
	}
}
