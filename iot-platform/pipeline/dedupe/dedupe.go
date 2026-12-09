// Package dedupe provides a bounded in-memory message id deduplication helper.
package dedupe

import "container/list"

type Tracker struct {
	capacity int
	items    map[string]*list.Element
	order    *list.List
}

func NewTracker(capacity int) *Tracker {
	if capacity <= 0 {
		capacity = 1024
	}
	return &Tracker{capacity: capacity, items: make(map[string]*list.Element), order: list.New()}
}

// SeenOrAdd reports whether key has already been seen. Keys are evicted FIFO
// when capacity is reached; this helper is an optimization, not correctness.
func (t *Tracker) SeenOrAdd(key string) bool {
	if _, ok := t.items[key]; ok {
		return true
	}
	element := t.order.PushBack(key)
	t.items[key] = element
	if t.order.Len() > t.capacity {
		oldest := t.order.Front()
		if oldest != nil {
			delete(t.items, oldest.Value.(string))
			t.order.Remove(oldest)
		}
	}
	return false
}
