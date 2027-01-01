package engine

import "sync"

// The steps a person sees while a drop is being worked on.
const (
	StepReceive  = "receive"
	StepCheck    = "check"
	StepIdentify = "identify"
	StepShelve   = "shelve"
)

const (
	eventLibrary = "library"
	// eventDetails says that sleeve found out more about songs. No file changed.
	eventDetails = "details"
)

// Event tells the web page that something changed.
type Event struct {
	Kind    string `json:"kind"` // drop, step, inbox, library, details, edit, job
	State   string `json:"state,omitempty"`
	Step    string `json:"step,omitempty"`
	Message string `json:"message,omitempty"`
	Drop    int64  `json:"drop,omitempty"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
}

const eventBuffer = 64

// Hub passes events to every open web page.
type Hub struct {
	last map[int64]Event // the current step of each running drop
	subs map[chan Event]struct{}
	mu   sync.Mutex
}

// NewHub returns an empty hub.
func NewHub() *Hub { return &Hub{subs: map[chan Event]struct{}{}, last: map[int64]Event{}} }

// Send never blocks. A page that is too slow misses events, and asks for the
// whole state again anyway.
func (h *Hub) Send(e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch e.Kind {
	case "step":
		h.last[e.Drop] = e
	case "drop":
		if e.State != "working" {
			delete(h.last, e.Drop)
		}
	}
	for c := range h.subs {
		select {
		case c <- e:
		default:
		}
	}
}

// Step returns what a drop is doing right now.
func (h *Hub) Step(drop int64) (Event, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	e, ok := h.last[drop]
	return e, ok
}

// Listen returns a channel with all events from now on, and a function that
// ends the subscription.
func (h *Hub) Listen() (events <-chan Event, stop func()) {
	c := make(chan Event, eventBuffer)
	h.mu.Lock()
	h.subs[c] = struct{}{}
	h.mu.Unlock()
	return c, func() {
		h.mu.Lock()
		delete(h.subs, c)
		h.mu.Unlock()
	}
}
