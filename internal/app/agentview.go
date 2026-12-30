package app

import (
	"cmp"
	"net/url"
	"strings"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/agent"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/torrent"
)

// visible returns a download that agents may see. The id can also be that of the question it came from.
func (a *agents) visible(id string, settings model.Settings) (model.Download, bool) {
	if q := a.questions.get(id); len(q.downloads) > 0 {
		id = q.downloads[0]
	}
	d, ok := a.engine.Download(id)
	return d, ok && (settings.AgentsSeeAll || d.Agent != "")
}

// items are the downloads with these ids, in their order. A question can have become more than one.
func (a *agents) items(ids []string, settings model.Settings) []agent.Item {
	items := []agent.Item{}
	for _, id := range ids {
		q := a.questions.get(id)
		if q.id != "" && len(q.downloads) == 0 {
			items = append(items, questionItem(q))
			continue
		}
		downloads := q.downloads
		if q.id == "" {
			downloads = []string{id}
		}
		for _, one := range downloads {
			if d, ok := a.visible(one, settings); ok {
				items = append(items, a.item(d))
			} else {
				items = append(items, agent.Item{ID: one, Question: q.id, State: agent.Unknown})
			}
		}
	}
	return items
}

// unfinished are the ids of the downloads that an agent may still change.
func (a *agents) unfinished(ids []string, settings model.Settings) []string {
	found := []string{}
	for _, item := range a.items(ids, settings) {
		if d, ok := a.visible(item.ID, settings); ok && d.Status != model.Finished {
			found = append(found, d.ID)
		}
	}
	return found
}

func questionItem(q question) agent.Item {
	return agent.Item{ID: q.id, URL: q.url, Name: q.name, State: cmp.Or(q.ended, agent.Asking)}
}

func refusedItem(w want) agent.Item {
	return agent.Item{URL: w.link.URL, Name: w.link.Name, State: agent.Refused, Problem: w.refused}
}

func nameOfLink(link BrowserLink) string {
	if link.Name == "" && link.Info != nil {
		return link.Info.Name
	}
	return cmp.Or(link.Name, model.NameFromLink(link.URL))
}

func (a *agents) item(d model.Download) agent.Item {
	item := agent.Item{
		ID: d.ID, URL: d.URL, Name: d.Name, State: stateOf(d, time.Now()), Question: a.questions.of(d.ID),
		Received: d.Received, Speed: int64(d.Speed), Folder: d.Folder, Checksum: d.Verdict,
	}
	if d.Size != nil {
		item.Size = *d.Size
		if d.Status == model.Active && d.Speed > 0 {
			item.Left = int64(float64(max(*d.Size-d.Received, 0)) / d.Speed)
		}
	}
	if item.State == agent.Snoozed {
		item.StartAt = time.UnixMilli(*d.StartAt).Format(time.RFC3339)
	}
	if d.Failure != nil {
		item.Problem = sentences(d.Failure)
	}
	if d.Security != nil && d.Security.Rating != "" {
		item.Security = strings.TrimSpace(d.Security.Title + ". " + d.Security.Detail)
	}
	if item.State == agent.Finished {
		// What the person cannot open, an agent does not get either.
		path, err := a.engine.Openable(d.ID)
		if err != nil {
			item.Problem = err.Error()
		} else {
			item.Path = path
		}
	}
	return item
}

func stateOf(d model.Download, now time.Time) agent.State {
	switch d.Status {
	case model.Active:
		return agent.Downloading
	case model.Paused:
		return agent.Paused
	case model.Failed:
		return agent.Failed
	case model.Finished:
		if d.Step == model.Checking || d.Security != nil && d.Security.Rating == "" {
			return agent.Checking
		}
		return agent.Finished
	}
	switch {
	case d.StartAt != nil && *d.StartAt > now.UnixMilli():
		return agent.Snoozed
	case d.Step == model.Offline:
		return agent.Offline
	}
	return agent.Queued
}

// short is a link that fits in one line.
func short(link string) string {
	if torrent.IsLink(link) {
		return cleanLabel(cmp.Or(model.NameFromLink(link), "a torrent"))
	}
	parsed, err := url.Parse(strings.TrimSpace(link))
	if err != nil || parsed.Host == "" {
		return "a link"
	}
	name := model.NameFromLink(link)
	if name == "" || name == parsed.Host {
		return parsed.Host
	}
	return cleanLabel(name + " (" + parsed.Host + ")")
}

// cleanLabel makes one line of a text that an agent wrote.
func cleanLabel(text string) string {
	const longest = 80
	text = strings.Join(strings.Fields(text), " ")
	if letters := []rune(text); len(letters) > longest {
		return string(letters[:longest-1]) + "…"
	}
	return text
}
