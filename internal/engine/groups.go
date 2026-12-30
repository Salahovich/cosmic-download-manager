package engine

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// GroupChanges is what can be edited about a group. Nil leaves it as it is.
type GroupChanges struct {
	Name      *string `json:"name"`
	Collapsed *bool   `json:"collapsed"`
}

// newGroup takes the time as the id, so that an id is never used twice.
func newGroup(name string) *model.Group {
	return &model.Group{ID: strconv.FormatInt(time.Now().UnixNano(), 10), Name: name}
}

// Group moves unfinished downloads into a new group. Finished ones stay where they are.
func (e *Engine) Group(ids []string, name string) error {
	if name = strings.TrimSpace(name); name == "" {
		return errors.New("Give the group a name.")
	}
	group := newGroup(name)
	e.mu.Lock()
	changed := []string{}
	for _, d := range e.pick(ids) {
		if d.Status == model.Finished {
			continue
		}
		d.Group = group.ID
		e.touch(d)
		changed = append(changed, d.ID)
	}
	if len(changed) > 0 {
		e.groups, e.groupsChanged = append(e.groups, group), true
	}
	changed = append(changed, e.tidyGroups()...)
	e.mu.Unlock()
	return errors.Join(e.save(changed...), e.saveGroups())
}

// Ungroup takes downloads out of their groups.
func (e *Engine) Ungroup(ids []string) error {
	e.mu.Lock()
	changed := []string{}
	for _, d := range e.pick(ids) {
		if d.Group != "" {
			d.Group = ""
			e.touch(d)
			changed = append(changed, d.ID)
		}
	}
	changed = append(changed, e.tidyGroups()...)
	e.mu.Unlock()
	return errors.Join(e.save(changed...), e.saveGroups())
}

func (e *Engine) EditGroup(id string, changes GroupChanges) error {
	e.mu.Lock()
	for _, g := range e.groups {
		if g.ID != id {
			continue
		}
		if changes.Name != nil && strings.TrimSpace(*changes.Name) != "" {
			g.Name = strings.TrimSpace(*changes.Name)
		}
		if changes.Collapsed != nil {
			g.Collapsed = *changes.Collapsed
		}
		e.groupsChanged = true
	}
	e.nudge()
	e.mu.Unlock()
	return e.saveGroups()
}

// tidyGroups dissolves the groups that have nothing left to download. It returns
// the downloads that were in them, which have to be saved. Call it with the lock.
func (e *Engine) tidyGroups() (loose []string) {
	if len(e.groups) == 0 {
		return nil
	}
	busy := map[string]bool{}
	for _, d := range e.list {
		if d.Status != model.Finished || d.Step != "" {
			busy[d.Group] = true
		}
	}
	before := len(e.groups)
	e.groups = slices.DeleteFunc(e.groups, func(g *model.Group) bool { return !busy[g.ID] })
	if len(e.groups) == before {
		return nil
	}
	e.groupsChanged = true
	for _, d := range e.list {
		if d.Group != "" && !busy[d.Group] {
			d.Group = ""
			e.touch(d)
			loose = append(loose, d.ID)
		}
	}
	e.nudge()
	return loose
}

// saveLoose saves what tidyGroups returned.
func (e *Engine) saveLoose(loose []string) error {
	if len(loose) == 0 {
		return nil
	}
	return errors.Join(e.save(loose...), e.saveGroups())
}

func (e *Engine) saveGroups() error {
	e.saving.Lock()
	defer e.saving.Unlock()
	e.mu.Lock()
	groups := e.copyGroups()
	e.mu.Unlock()
	return e.store.SaveGroups(groups)
}

func (e *Engine) copyGroups() []model.Group {
	groups := make([]model.Group, 0, len(e.groups))
	for _, g := range e.groups {
		groups = append(groups, *g)
	}
	return groups
}
