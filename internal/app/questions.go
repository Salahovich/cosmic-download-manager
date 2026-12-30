package app

import (
	"crypto/rand"
	"slices"
	"strings"
	"sync"

	"github.com/Salahovich/cosmic-download-manager/internal/agent"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

const (
	// mostOpen is how many questions of agents can wait for the person.
	mostOpen = 200
	// mostKept is how many questions are remembered at all, so that an agent can still ask what became of them.
	mostKept = 1000
)

// question is a link that an agent wants, while the person decides.
type question struct {
	id, agent, url, name string
	// downloads are what came of it. A playlist can become more than one.
	downloads []string
	// ended is empty while the person can still say yes.
	ended agent.State
}

func (q *question) open() bool { return q.ended == "" && len(q.downloads) == 0 }

// questions are those since the start of Cosmic, oldest first.
type questions struct {
	mu   sync.Mutex
	list []*question
}

// add returns the id of a new question, or of the same one when it is still open.
func (all *questions) add(by, url, name string) (id string, fresh bool) {
	all.mu.Lock()
	defer all.mu.Unlock()
	for _, q := range all.list {
		if q.open() && q.agent == by && q.url == url {
			return q.id, false
		}
	}
	// It is not a number, because an agent can still know those from before Cosmic was closed.
	q := &question{id: "ask-" + strings.ToLower(rand.Text()[:8]), agent: by, url: url, name: name}
	all.list = append(all.list, q)
	if len(all.list) > mostKept {
		if old := slices.IndexFunc(all.list, func(q *question) bool { return !q.open() }); old >= 0 {
			all.list = slices.Delete(all.list, old, old+1)
		}
	}
	return q.id, true
}

func (all *questions) find(id string) *question {
	if at := slices.IndexFunc(all.list, func(q *question) bool { return q.id == id }); at >= 0 {
		return all.list[at]
	}
	return nil
}

// get returns a copy, which is empty when there is none.
func (all *questions) get(id string) question {
	all.mu.Lock()
	defer all.mu.Unlock()
	if q := all.find(id); q != nil {
		found := *q
		found.downloads = slices.Clone(q.downloads)
		return found
	}
	return question{}
}

// open returns those that the person has not answered.
func (all *questions) open() []question {
	all.mu.Lock()
	defer all.mu.Unlock()
	found := []question{}
	for _, q := range all.list {
		if q.open() {
			found = append(found, *q)
		}
	}
	return found
}

// end closes a question that is still open.
func (all *questions) end(id string, as agent.State) bool {
	all.mu.Lock()
	defer all.mu.Unlock()
	q := all.find(id)
	if q == nil || !q.open() {
		return false
	}
	q.ended = as
	return true
}

// sign puts the name of the agent on what the person agreed to.
func (all *questions) sign(entries []model.NewDownload) {
	all.mu.Lock()
	defer all.mu.Unlock()
	for index := range entries {
		if q := all.find(entries[index].Question); q != nil {
			entries[index].Agent = q.agent
		}
	}
}

// answered notes which downloads came of the questions. The ids are in the order of the entries.
func (all *questions) answered(entries []model.NewDownload, ids []string) {
	all.mu.Lock()
	defer all.mu.Unlock()
	for index, entry := range entries {
		if q := all.find(entry.Question); q != nil {
			q.downloads, q.ended = append(q.downloads, ids[index]), ""
		}
	}
}

// of returns the question that a download came from, or nothing.
func (all *questions) of(download string) string {
	all.mu.Lock()
	defer all.mu.Unlock()
	for _, q := range all.list {
		if slices.Contains(q.downloads, download) {
			return q.id
		}
	}
	return ""
}
