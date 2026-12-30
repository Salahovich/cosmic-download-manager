package engine

import "sync"

// memory keeps what is known of links until they are downloaded. It forgets
// everything when it is full, because nobody downloads that much one by one.
type memory[T any] struct {
	most int

	mu    sync.Mutex
	links map[string]T
}

func newMemory[T any](most int) *memory[T] { return &memory[T]{most: most, links: map[string]T{}} }

func (m *memory[T]) keep(link string, known T) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.links) >= m.most {
		clear(m.links)
	}
	m.links[link] = known
}

func (m *memory[T]) forget(link string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.links, link)
}

func (m *memory[T]) of(link string) (known T, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	known, ok = m.links[link]
	return known, ok
}
