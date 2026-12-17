package memory

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/model"
)

// File is a single-process JSON store. Share one instance per directory.
type File struct {
	dir string
	mu  sync.Mutex
}

func Open(dir string) (*File, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &File{dir: dir}, nil
}

func (f *File) path(s identity.Scope, note bool) string {
	if note {
		s.ConversationID = ""
	}
	b, _ := json.Marshal(s)
	return filepath.Join(f.dir, fmt.Sprintf("%x.json", sha256.Sum256(b)))
}

func read(path string, dst any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}

func (f *File) save(ctx context.Context, path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(f.dir, ".tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func (f *File) Read(ctx context.Context, s identity.Scope) ([]model.Message, string, error) {
	if err := s.Validate(); err != nil {
		return nil, "", err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var h []model.Message
	var note string
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if err := read(f.path(s, false), &h); err != nil {
		return nil, "", err
	}
	err := read(f.path(s, true), &note)
	return h, note, err
}

func (f *File) Append(ctx context.Context, s identity.Scope, m ...model.Message) error {
	if err := s.Validate(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var h []model.Message
	p := f.path(s, false)
	if err := read(p, &h); err != nil {
		return err
	}
	return f.save(ctx, p, append(h, m...))
}

func (f *File) SetNote(ctx context.Context, s identity.Scope, n string) error {
	if err := s.Validate(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.save(ctx, f.path(s, true), n)
}
