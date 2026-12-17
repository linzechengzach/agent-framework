// Package learning stores feedback and policy evidence without raw dialogue.
package learning

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/strategy"
)

// Key deliberately separates tenants, roles, policy revisions and state buckets.
type Key struct{ OwnerID, AgentID, Policy, Bucket string }
type Record struct {
	ID                     string
	At                     time.Time
	Scope                  identity.Scope
	Policy, Bucket, Action string
	Tools                  []string
	Turns                  int
	Score                  *float64 `json:",omitempty"`
}

func (r Record) Key() Key { return Key{r.Scope.OwnerID, r.Scope.AgentID, r.Policy, r.Bucket} }
func copyRecord(r Record) Record {
	r.Tools = slices.Clone(r.Tools)
	if r.Score != nil {
		v := *r.Score
		r.Score = &v
	}
	return r
}

func valid(score float64) bool { return !math.IsNaN(score) && score >= 0 && score <= 1 }

type Store struct {
	mu      sync.RWMutex
	path    string
	records []Record
	stats   map[Key]map[string]strategy.Stat
}

func New() *Store { return &Store{stats: make(map[Key]map[string]strategy.Stat)} }

// Open uses an atomic snapshot file. Use one Store per path and process.
func Open(path string) (*Store, error) {
	if path == "" {
		return nil, errors.New("empty feedback path")
	}
	s := New()
	s.path = path
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(b, &s.records); err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, r := range s.records {
		if ids[r.ID] || r.ID == "" || !validRecord(r) {
			return nil, errors.New("invalid learning snapshot")
		}
		ids[r.ID] = true
		s.add(r)
	}
	return s, nil
}

func validRecord(r Record) bool {
	return r.Scope.Validate() == nil && r.Policy != "" && r.Bucket != "" && r.Action != "" && (r.Score == nil || valid(*r.Score))
}

func (s *Store) add(r Record) {
	if r.Score == nil {
		return
	}
	k := r.Key()
	if s.stats[k] == nil {
		s.stats[k] = map[string]strategy.Stat{}
	}
	v := s.stats[k][r.Action]
	v.Count++
	v.Mean += (*r.Score - v.Mean) / float64(v.Count)
	s.stats[k][r.Action] = v
}

func (s *Store) Stats(k Key) map[string]strategy.Stat {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := map[string]strategy.Stat{}
	for n, v := range s.stats[k] {
		out[n] = v
	}
	return out
}

// persist runs under the write lock, before publishing the new statistics.
func (s *Store) persist(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.path == "" {
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".learning-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s.records)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return os.Rename(f.Name(), s.path)
}

func (s *Store) Append(ctx context.Context, r Record) (Record, error) {
	if !validRecord(r) {
		return Record{}, errors.New("invalid learning record")
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return Record{}, err
	}
	r.ID = hex.EncodeToString(b[:])
	r.At = time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records = append(s.records, copyRecord(r))
	if err := s.persist(ctx); err != nil {
		s.records = s.records[:len(s.records)-1]
		return Record{}, err
	}
	s.add(r)
	return r, nil
}

// Feedback accepts exactly one trusted score per pending record.
func (s *Store) Feedback(ctx context.Context, scope identity.Scope, id string, score float64) error {
	if !valid(score) {
		return errors.New("score outside [0,1]")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.records {
		r := &s.records[i]
		if r.ID != id || r.Scope != scope {
			continue
		}
		if r.Score != nil {
			return errors.New("already scored")
		}
		r.Score = &score
		if err := s.persist(ctx); err != nil {
			r.Score = nil
			return err
		}
		s.add(*r)
		return nil
	}
	return errors.New("unknown record or scope")
}

func (s *Store) Records(scope identity.Scope) []Record {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []Record
	for _, r := range s.records {
		if r.Scope == scope {
			out = append(out, copyRecord(r))
		}
	}
	return out
}

// Export writes JSON Lines for the requested scope only. IDs may be sensitive.
func (s *Store) Export(w io.Writer, scope identity.Scope) error {
	enc := json.NewEncoder(w)
	for _, r := range s.Records(scope) {
		if err := enc.Encode(r); err != nil {
			return err
		}
	}
	return nil
}
