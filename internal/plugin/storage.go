package plugin

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Storage is the per-plugin key/value store exposed to Lua as oen.storage.
type Storage interface {
	Get(key string) (string, bool)
	Set(key, value string) error
}

// FileStorage keeps a JSON object of string keys and values in one file. It
// is created lazily so plugins that never store data leave no files behind.
type FileStorage struct {
	mu     sync.Mutex
	path   string
	data   map[string]string
	loaded bool
}

// NewFileStorage returns a storage backed by path.
func NewFileStorage(path string) *FileStorage {
	return &FileStorage{path: path}
}

func (s *FileStorage) loadLocked() error {
	if s.loaded {
		return nil
	}
	s.data = map[string]string{}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.loaded = true
			return nil
		}
		return err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return err
		}
	}
	if s.data == nil {
		s.data = map[string]string{}
	}
	s.loaded = true
	return nil
}

// Get returns the stored value for key.
func (s *FileStorage) Get(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return "", false
	}
	v, ok := s.data[key]
	return v, ok
}

// Set stores value under key and persists the whole map atomically.
func (s *FileStorage) Set(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return err
	}
	s.data[key] = value
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return atomicWriteFile(s.path, raw)
}

// atomicWriteFile writes data to a temporary file in the target directory and
// renames it over path, creating parent directories when needed.
func atomicWriteFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".oen-write-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	_ = tmp.Chmod(0o644)
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}
