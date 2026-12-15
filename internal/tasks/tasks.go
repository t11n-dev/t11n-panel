// Package tasks tracks long-running jobs (installs, deploys) and fans their
// log lines out to any number of SSE subscribers.
package tasks

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

const (
	maxLines  = 5000
	keepAfter = time.Hour
)

type Status string

const (
	Running Status = "running"
	Success Status = "success"
	Failed  Status = "failed"
)

type Task struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Status   Status    `json:"status"`
	Error    string    `json:"error,omitempty"`
	Started  time.Time `json:"started"`
	Finished time.Time `json:"finished,omitzero"`

	mu    sync.Mutex
	lines []string
	subs  map[chan string]struct{}
	done  chan struct{}
}

type Manager struct {
	mu    sync.Mutex
	tasks map[string]*Task
}

func NewManager() *Manager { return &Manager{tasks: map[string]*Task{}} }

// Start runs fn in the background. fn must honour ctx.
func (m *Manager) Start(ctx context.Context, title string, fn func(ctx context.Context, log func(string)) error) *Task {
	b := make([]byte, 8)
	rand.Read(b)
	t := &Task{ID: hex.EncodeToString(b), Title: title, Status: Running, Started: time.Now(),
		subs: map[chan string]struct{}{}, done: make(chan struct{})}
	m.mu.Lock()
	m.tasks[t.ID] = t
	m.mu.Unlock()

	go func() {
		err := fn(ctx, t.append)
		t.mu.Lock()
		t.Finished = time.Now()
		if err != nil {
			t.Status, t.Error = Failed, err.Error()
		} else {
			t.Status = Success
		}
		for ch := range t.subs {
			close(ch)
		}
		t.subs = nil
		close(t.done)
		t.mu.Unlock()
		m.gc()
	}()
	return t
}

func (m *Manager) Get(id string) (*Task, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[id]
	return t, ok
}

func (m *Manager) gc() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, t := range m.tasks {
		select {
		case <-t.done:
			if time.Since(t.Finished) > keepAfter {
				delete(m.tasks, id)
			}
		default:
		}
	}
}

func (t *Task) append(line string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.lines) >= maxLines {
		t.lines = t.lines[1:]
	}
	t.lines = append(t.lines, line)
	for ch := range t.subs {
		select {
		case ch <- line:
		default: // slow subscriber: drop the line rather than block the job
		}
	}
}

// Subscribe returns the lines so far and a channel of new lines, closed when
// the task ends. unsubscribe must be called.
func (t *Task) Subscribe() (backlog []string, ch <-chan string, unsubscribe func()) {
	t.mu.Lock()
	defer t.mu.Unlock()
	backlog = append([]string(nil), t.lines...)
	c := make(chan string, 256)
	if t.subs == nil { // already finished
		close(c)
		return backlog, c, func() {}
	}
	t.subs[c] = struct{}{}
	return backlog, c, func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.subs != nil {
			if _, ok := t.subs[c]; ok {
				delete(t.subs, c)
				close(c)
			}
		}
	}
}

// Snapshot returns a copy safe to JSON-encode.
func (t *Task) Snapshot() Task {
	t.mu.Lock()
	defer t.mu.Unlock()
	return Task{ID: t.ID, Title: t.Title, Status: t.Status, Error: t.Error, Started: t.Started, Finished: t.Finished}
}
