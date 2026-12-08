package persist

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/liamg/oriel/core"
	"github.com/liamg/oriel/internal/atomicfile"
)

// Picks keeps the agent and model the user last started a session on (last-agent.json), which outlives the session.
type Picks struct {
	path   string
	log    *slog.Logger
	mu     sync.Mutex
	last   core.LastAgent
	stop   func()
	closed bool
}

// NewPicks keeps the last pick in home, logging to log what it can't save.
func NewPicks(home string, log *slog.Logger) *Picks {
	return &Picks{path: filepath.Join(home, "last-agent.json"), log: log}
}

// Restore puts the last pick back on store, if one was saved.
func (p *Picks) Restore(store core.Store) error {
	b, err := os.ReadFile(p.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var last core.LastAgent
	if err := json.Unmarshal(b, &last); err != nil || last.Provider == "" {
		return nil // one that can't be read is none
	}
	p.mu.Lock()
	p.last = last
	p.mu.Unlock()
	return store.Apply(core.AgentPicked{LastAgent: last})
}

// Track saves each pick.
func (p *Picks) Track(store core.Store) {
	p.stop = store.Subscribe(core.Filter{}, func(ev core.Event) {
		if e, ok := ev.(core.AgentPicked); ok {
			p.save(e.LastAgent)
		}
	})
}

// Close stops saving, once a save under way has finished.
func (p *Picks) Close() {
	if p.stop != nil {
		p.stop()
	}
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
}

func (p *Picks) save(last core.LastAgent) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || last == p.last {
		return
	}
	b, err := json.Marshal(last)
	if err == nil {
		err = atomicfile.Write(p.path, b, 0o600)
	}
	if err != nil {
		p.log.Warn("the last agent picked not saved", "path", p.path, "err", err)
		return
	}
	p.last = last
}
