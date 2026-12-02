package stats

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/liamg/oriel/agent/price"
	"github.com/liamg/oriel/agent/usage"
	"github.com/liamg/oriel/internal/atomicfile"
)

// cacheVersion changes with the shape of a scan: a stats file from another is dropped and the logs read again.
const cacheVersion = 5

// Log is a file a session's agent writes, in a format the store's formats name.
type Log struct {
	Path   string `json:"path"`
	Format string `json:"format"`
}

// Store keeps every session's scans, and keeps them in a stats file, so a restart reads only what's been written
// since rather than every log again. A log read at other prices than the book's is read again, if it's still there.
type Store struct {
	// Log is told what the store can't save; nothing is if nil.
	Log *slog.Logger

	file    string
	prices  func() *price.Book
	formats func(name string) (usage.Format, bool)

	mu       sync.Mutex
	loaded   bool
	dirty    bool             // read since the stats file was last written
	scans    map[string]*Scan // by session, then path: key(session, path)
	snapshot *price.Book
}

// NewStore keeps its scans in file ("" keeps them in memory only), priced with the book prices gives (the
// snapshot's if nil). formats finds how a log in each format is read; a log in one it doesn't know isn't read.
func NewStore(file string, prices func() *price.Book, formats func(name string) (usage.Format, bool)) *Store {
	return &Store{file: file, prices: prices, formats: formats, scans: map[string]*Scan{}}
}

// book is the prices to read with.
func (s *Store) book() *price.Book {
	if s.prices != nil {
		if b := s.prices(); b != nil {
			return b
		}
	}
	if s.snapshot == nil {
		s.snapshot = price.Default()
	}
	return s.snapshot
}

func key(session, path string) string { return session + "\x00" + path }

type cacheFile struct {
	Version int              `json:"version"`
	Scans   map[string]*Scan `json:"scans"`
}

// Scan brings session's logs up to date, reading only what each has had appended, and returns their scans. Save
// keeps what it read.
func (s *Store) Scan(session string, logs []Log) []*Scan {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	b := s.book()
	var out []*Scan
	for _, l := range logs {
		k := key(session, l.Path)
		sc := s.scans[k]
		fi, err := statLog(l.Path)
		var f usage.Format
		if s.formats != nil {
			f, _ = s.formats(l.Format)
		}
		if sc == nil || err == nil && sc.Priced != b.Version() {
			sc = New(l.Path, f)
			s.scans[k] = sc
		}
		sc.format = f
		if err == nil && (fi.Size() != sc.Size || sc.Offset == 0) {
			sc.Prices(b)
			s.dirty = sc.Read() || s.dirty
		}
		out = append(out, sc)
	}
	return out
}

// Save writes the stats file, if a Scan read anything since it was last written.
func (s *Store) Save() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dirty {
		s.save()
		s.dirty = false
	}
}

// Prune drops the scans of logs that are gone, but those of sessions keep says to keep: a log no session reads any
// more is never asked for again, and the stats file would carry it, written whole, forever. Save writes what's left.
func (s *Store) Prune(keep func(session string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	for k, sc := range s.scans {
		session, _, _ := strings.Cut(k, "\x00")
		if keep(session) {
			continue
		}
		if _, err := statLog(sc.Path); errors.Is(err, fs.ErrNotExist) {
			delete(s.scans, k)
			s.dirty = true
		}
	}
}

// Scans are what was last read of session's logs, without reading them.
func (s *Store) Scans(session string) []*Scan {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	var out []*Scan
	for k, sc := range s.scans {
		if len(k) > len(session) && k[:len(session)+1] == session+"\x00" {
			out = append(out, sc)
		}
	}
	return out
}

func (s *Store) load() {
	if s.loaded {
		return
	}
	s.loaded = true
	if s.file == "" {
		return
	}
	b, err := os.ReadFile(s.file)
	if err != nil {
		return
	}
	var c cacheFile
	if json.Unmarshal(b, &c) != nil || c.Version != cacheVersion {
		return
	}
	for k, sc := range c.Scans {
		if sc != nil {
			sc.ensure()
			s.scans[k] = sc
		}
	}
}

// save writes the stats file, atomically.
func (s *Store) save() {
	if s.file == "" {
		return
	}
	c := cacheFile{Version: cacheVersion, Scans: maps.Clone(s.scans)}
	b, err := json.Marshal(c)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(s.file), 0o755)
	}
	if err == nil {
		err = atomicfile.Write(s.file, b, 0o644)
	}
	if err != nil && s.Log != nil {
		s.Log.Warn("the stats file not saved", "path", s.file, "err", err)
	}
}
