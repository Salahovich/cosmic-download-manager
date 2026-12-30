package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/agent"
	"github.com/Salahovich/cosmic-download-manager/internal/engine"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

const (
	usualList, mostList = 25, 100
	// findTime is how long an agent waits for the files of a website. It gets what was found until then.
	findTime = 45 * time.Second
	// mostActivity is how much of what agents did the person can see.
	mostActivity = 50
)

// Activity is one thing that an agent did.
type Activity struct {
	At    int64  `json:"at"`
	Agent string `json:"agent"`
	Text  string `json:"text"`
}

// agents answers AI agents. It decides what they may do and see, and the person sees all of it.
type agents struct {
	engine *engine.Engine
	// ask shows links to the person, who can download them.
	ask func(links []BrowserLink)
	// takeBack closes the window with a question, if it has one of its own.
	takeBack func(question string)
	// started tells the person about downloads that nobody was asked about.
	started func(by string, entries []model.NewDownload)
	// open shows the window, with a download or with an empty id.
	open func(id string)
	// changed says that there is something new in the settings page.
	changed func()

	questions questions
	mu        sync.Mutex
	// activity has the latest first.
	activity []Activity
}

func (a *agents) answer(ctx context.Context, r agent.Request) agent.Reply {
	if r.Do == agent.Hello {
		a.changed()
		return agent.Reply{}
	}
	settings := a.engine.Settings()
	if settings.Agents == model.AgentsOff {
		return agent.Reply{Problem: "The user does not let AI agents use Cosmic. It is a setting of Cosmic, under AI agents."}
	}
	switch r.Do {
	case agent.Inspect:
		a.note(r.Agent, "Looked at "+short(r.Link))
		return a.inspect(ctx, r)
	case agent.Find:
		a.note(r.Agent, "Looked for files on "+short(r.Link))
		return a.find(ctx, r)
	case agent.Download:
		return a.download(ctx, r, settings)
	case agent.List:
		a.note(r.Agent, "Looked at the list")
		return a.list(r, settings)
	case agent.Status:
		return agent.Reply{Items: a.items(r.IDs, settings)}
	case agent.Change:
		return a.change(r, settings)
	case agent.Cancel:
		return a.cancel(r, settings)
	case agent.Show:
		id := ""
		if len(r.IDs) > 0 {
			d, ok := a.visible(r.IDs[0], settings)
			if !ok {
				return agent.Reply{Problem: "There is no download with this id."}
			}
			id = d.ID
		}
		a.note(r.Agent, "Opened Cosmic")
		a.open(id)
		return agent.Reply{Items: a.items(r.IDs, settings)}
	}
	return agent.Reply{Problem: "This Cosmic does not know what you ask. Tell the user to install the newest one."}
}

func (a *agents) inspect(ctx context.Context, r agent.Request) agent.Reply {
	info, err := a.engine.Inspect(ctx, strings.TrimSpace(r.Link))
	if err == nil && r.Inside && !info.Torrent && !info.Video {
		info.Files, err = a.engine.LookInside(ctx, info.URL)
	}
	if err != nil {
		return agent.Reply{Problem: sentences(err)}
	}
	return agent.Reply{Info: &info}
}

func (a *agents) find(ctx context.Context, r agent.Request) agent.Reply {
	depth := cmp.Or(r.Depth, "page")
	if !slices.Contains([]string{"page", "linked", "site"}, depth) {
		return agent.Reply{Problem: "depth is page, linked or site."}
	}
	ctx, cancel := context.WithTimeout(ctx, findTime)
	defer cancel()
	found, err := a.engine.FindFiles(ctx, strings.TrimSpace(r.Link), depth, func(int, int) {})
	if err != nil {
		return agent.Reply{Problem: sentences(err)}
	}
	return agent.Reply{Found: &found}
}

// download asks the person, or starts at once when agents may do that.
func (a *agents) download(ctx context.Context, r agent.Request, settings model.Settings) agent.Reply {
	folder, err := checkFolder(r.Folder)
	switch {
	case err != nil:
		return agent.Reply{Problem: err.Error()}
	case len(r.Wanted) == 0:
		return agent.Reply{Problem: "files is empty."}
	case len(r.Wanted) > agent.MostLinks:
		return agent.Reply{Problem: fmt.Sprintf("These are too many at once. Ask for at most %d.", agent.MostLinks)}
	case r.StartAt != nil && *r.StartAt <= time.Now().UnixMilli():
		return agent.Reply{Problem: "start_at has already passed."}
	case len(a.questions.open())+len(r.Wanted) > mostOpen:
		return agent.Reply{Problem: "The user has not answered your earlier questions yet. Wait until they have."}
	}
	wants := look(ctx, a.engine, r.Wanted)
	if ctx.Err() != nil {
		return agent.Reply{Problem: "Nobody waits for the answer any more."}
	}
	asks, good := settings.Agents != model.StartForAgents, 0
	for _, w := range wants {
		asked := w.link.Asked
		asked.Agent, asked.Folder, asked.Group, asked.StartAt, asked.OneByOne = r.Agent, folder, cleanLabel(r.Group), r.StartAt, r.OneByOne
		if w.refused == "" {
			good++
			asks = asks || w.needsPerson(settings)
		}
	}
	if good > 0 {
		a.note(r.Agent, "Asked for "+count(good, "download"))
	}
	if asks {
		return a.askAbout(wants, r.Agent)
	}
	return a.start(wants, r, settings)
}

func (a *agents) askAbout(wants []want, by string) agent.Reply {
	items, links := []agent.Item{}, []BrowserLink{}
	for _, w := range wants {
		if w.refused != "" {
			items = append(items, refusedItem(w))
			continue
		}
		id, fresh := a.questions.add(by, w.link.URL, nameOfLink(w.link))
		w.link.Asked.Question = id
		if fresh {
			links = append(links, w.link)
		}
		items = append(items, questionItem(a.questions.get(id)))
	}
	if len(links) > 0 {
		a.ask(links)
	}
	return agent.Reply{Items: items}
}

func (a *agents) start(wants []want, r agent.Request, settings model.Settings) agent.Reply {
	items, places, entries := make([]agent.Item, len(wants)), []int{}, []model.NewDownload{}
	for index, w := range wants {
		if w.refused != "" {
			items[index] = refusedItem(w)
			continue
		}
		places, entries = append(places, index), append(entries, w.download(r.Agent, settings))
	}
	if len(entries) == 0 {
		return agent.Reply{Items: items}
	}
	ids, err := a.engine.AddAll(entries, cleanLabel(r.Group))
	if err != nil {
		return agent.Reply{Problem: sentences(err)}
	}
	for index, item := range a.items(ids, settings) {
		items[places[index]] = item
	}
	a.started(r.Agent, entries)
	return agent.Reply{Items: items}
}

func (a *agents) list(r agent.Request, settings model.Settings) agent.Reply {
	items := []agent.Item{}
	for _, q := range a.questions.open() {
		items = append(items, questionItem(q))
	}
	for _, d := range a.engine.State().Downloads {
		if settings.AgentsSeeAll || d.Agent != "" {
			items = append(items, a.item(d))
		}
	}
	slices.Reverse(items)
	if r.Only != "" {
		items = slices.DeleteFunc(items, func(item agent.Item) bool { return string(item.State) != r.Only })
	}
	most := min(cmp.Or(max(r.Most, 0), usualList), mostList)
	if len(items) > most {
		return agent.Reply{Items: items[:most], All: len(items)}
	}
	return agent.Reply{Items: items}
}

func (a *agents) change(r agent.Request, settings model.Settings) agent.Reply {
	ids := a.unfinished(r.IDs, settings)
	var err error
	done := ""
	switch r.Change {
	case agent.Pause:
		done, err = "Paused ", a.engine.Pause(ids)
	case agent.Resume:
		done, err = "Resumed ", a.engine.Resume(ids)
	case agent.StartNow:
		done, err = "Started ", a.engine.StartNow(ids)
	case agent.Snooze:
		if r.StartAt == nil {
			return agent.Reply{Problem: "snooze needs start_at."}
		}
		done, err = "Snoozed ", a.engine.Snooze(ids, *r.StartAt)
	default:
		return agent.Reply{Problem: "action is pause, resume, start_now or snooze."}
	}
	if err != nil {
		return agent.Reply{Problem: sentences(err)}
	}
	if len(ids) > 0 {
		a.note(r.Agent, done+count(len(ids), "download"))
	}
	return agent.Reply{Items: a.items(r.IDs, settings)}
}

func (a *agents) cancel(r agent.Request, settings model.Settings) agent.Reply {
	taken := 0
	for _, id := range r.IDs {
		if a.questions.end(id, agent.Withdrawn) {
			taken++
			a.takeBack(id)
		}
	}
	ids := a.unfinished(r.IDs, settings)
	before := a.items(r.IDs, settings)
	if len(ids) > 0 {
		if err := a.engine.Remove(ids, false); err != nil {
			return agent.Reply{Problem: sentences(err)}
		}
	}
	if taken += len(ids); taken > 0 {
		a.note(r.Agent, "Cancelled "+count(taken, "download"))
	}
	for index := range before {
		if slices.Contains(ids, before[index].ID) {
			before[index] = agent.Item{ID: before[index].ID, Name: before[index].Name, State: agent.Withdrawn}
		}
	}
	return agent.Reply{Items: before}
}

// note remembers what an agent did. The same thing again only gets a new time.
func (a *agents) note(by, text string) {
	a.mu.Lock()
	now := Activity{At: time.Now().UnixMilli(), Agent: by, Text: text}
	a.activity = slices.DeleteFunc(a.activity, func(old Activity) bool { return old.Agent == by && old.Text == text && now.At-old.At < 60_000 })
	a.activity = slices.Insert(a.activity, 0, now)
	a.activity = a.activity[:min(len(a.activity), mostActivity)]
	a.mu.Unlock()
	a.changed()
}

func (a *agents) lately() []Activity {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]Activity{}, a.activity...)
}

func count(number int, thing string) string {
	if number == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", number, thing)
}
