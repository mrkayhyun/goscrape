// Package storage provides in-memory and file-based storage for adaptive element tracking.
package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

// ElementProperties holds stored properties of an element for adaptive tracking.
// This mirrors the parser.ElementProperties but is defined here to avoid circular imports.
type ElementProperties struct {
	Tag        string            `json:"tag"`
	Text       string            `json:"text"`
	Attrs      map[string]string `json:"attrs"`
	Path       string            `json:"path"`
	SiblingIdx int               `json:"sibling_idx"`
	ParentTag  string            `json:"parent_tag"`
}

// MemoryStorage is a thread-safe in-memory store for element properties.
type MemoryStorage struct {
	mu   sync.RWMutex
	data map[string]*ElementProperties
}

// NewMemoryStorage creates a new MemoryStorage.
func NewMemoryStorage() *MemoryStorage {
	return &MemoryStorage{data: make(map[string]*ElementProperties)}
}

// Save stores element properties under the given id.
func (m *MemoryStorage) Save(id string, props *ElementProperties) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[id] = props
	return nil
}

// Load retrieves element properties by id.
func (m *MemoryStorage) Load(id string) (*ElementProperties, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	props, ok := m.data[id]
	if !ok {
		return nil, fmt.Errorf("no element stored with id %q", id)
	}
	return props, nil
}

// Delete removes a stored element by id.
func (m *MemoryStorage) Delete(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, id)
}

// FileStorage persists element properties to a JSON file.
type FileStorage struct {
	mu       sync.RWMutex
	filepath string
	data     map[string]*ElementProperties
}

// NewFileStorage creates a FileStorage backed by the given file path.
// If the file exists, it loads existing data.
func NewFileStorage(filepath string) (*FileStorage, error) {
	fs := &FileStorage{
		filepath: filepath,
		data:     make(map[string]*ElementProperties),
	}
	if err := fs.load(); err != nil {
		return nil, err
	}
	return fs, nil
}

// Save stores element properties and persists to disk.
func (f *FileStorage) Save(id string, props *ElementProperties) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.data[id] = props
	return f.persist()
}

// Load retrieves element properties by id.
func (f *FileStorage) Load(id string) (*ElementProperties, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	props, ok := f.data[id]
	if !ok {
		return nil, fmt.Errorf("no element stored with id %q", id)
	}
	return props, nil
}

// Delete removes a stored element and persists to disk.
func (f *FileStorage) Delete(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.data, id)
	return f.persist()
}

func (f *FileStorage) load() error {
	data, err := os.ReadFile(f.filepath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read storage file: %w", err)
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, &f.data)
}

func (f *FileStorage) persist() error {
	data, err := json.MarshalIndent(f.data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(f.filepath, data, 0o644)
}
