package engine

import (
	"encoding/json"
	"testing"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

func (f *fixture) groups(want ...string) []model.Group {
	f.t.Helper()
	groups := f.State().Groups
	names := []string{}
	for _, g := range groups {
		names = append(names, g.Name)
	}
	if len(names) != len(want) {
		f.t.Fatalf("groups %q, want %q", names, want)
	}
	for index := range want {
		if names[index] != want[index] {
			f.t.Fatalf("groups %q, want %q", names, want)
		}
	}
	return groups
}

func TestGroups(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 3*megabyte, megabyte))
	links := []model.NewDownload{{URL: f.site.URL + "/1.bin"}, {URL: f.site.URL + "/2.bin"}, {URL: f.site.URL + "/3.bin"}}
	f.check(f.Add(links[:1], "Alone"))
	f.groups()
	f.check(f.Add(links, " Together "))
	group := f.groups("Together")[0]
	ids := []string{}
	for _, d := range f.State().Downloads[1:] {
		if d.Group != group.ID {
			t.Errorf("%s is in group %q", d.Name, d.Group)
		}
		ids = append(ids, d.ID)
	}

	f.check(f.EditGroup(group.ID, GroupChanges{Name: new("Renamed"), Collapsed: new(true)}))
	f.Close()
	f.open()
	if again := f.groups("Renamed")[0]; again.ID != group.ID || !again.Collapsed || f.get(ids[0]).Group != group.ID {
		t.Errorf("after a restart: %+v, %q", again, f.get(ids[0]).Group)
	}

	f.check(f.Ungroup(ids[:1]))
	f.check(f.Group(ids[1:2], "Second"))
	f.groups("Renamed", "Second")
	f.check(f.Remove(ids[2:], true))
	f.groups("Second")

	// A finished download cannot be in a group, and the last one ends it.
	f.is(ids[1], model.Finished)
	f.until("the group ends", func() bool { return len(f.State().Groups) == 0 && f.get(ids[1]).Group == "" })
	f.check(f.Group(ids[1:2], "Too late"))
	f.groups()
	if f.Group(ids[:1], " ") == nil {
		t.Error("a group without a name was made")
	}
}

func TestGroupKeepsItsFinishedDownloads(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 2*megabyte, 0))
	f.check(f.UpdateSettings(map[string]json.RawMessage{"simultaneous": json.RawMessage("1")}))
	f.check(f.Add([]model.NewDownload{{URL: f.site.URL + "/1.bin"}, {URL: f.site.URL + "/2.bin", SpeedLimit: new(int64(1000))}}, "Two"))
	list := f.State().Downloads
	f.is(list[0].ID, model.Finished)
	f.groups("Two")
	if f.get(list[0].ID).Group == "" {
		t.Error("the finished one no longer counts for its group")
	}
}

func TestSyncReportsAtOnce(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, megabyte, 0))
	before := f.Sync()
	f.check(f.UpdateSettings(map[string]json.RawMessage{"showSpeed": json.RawMessage("false")}))
	if after := f.Sync(); after <= before || f.Sync() != after {
		t.Errorf("number %d, then %d", before, after)
	}
}
