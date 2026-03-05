package parser

import (
	"github.com/mrkayhyun/goscrape/pkg/storage"
)

// StorageAdapter adapts storage.MemoryStorage / storage.FileStorage to AdaptiveStorage.
// Since ElementProperties is defined in both packages identically, we bridge them here.

// MemoryStorageAdapter wraps storage.MemoryStorage for use as AdaptiveStorage.
type MemoryStorageAdapter struct {
	s *storage.MemoryStorage
}

// NewMemoryStorage creates a new in-memory adaptive storage.
func NewMemoryStorage() *MemoryStorageAdapter {
	return &MemoryStorageAdapter{s: storage.NewMemoryStorage()}
}

func (a *MemoryStorageAdapter) Save(id string, props *ElementProperties) error {
	return a.s.Save(id, toStorageProps(props))
}

func (a *MemoryStorageAdapter) Load(id string) (*ElementProperties, error) {
	p, err := a.s.Load(id)
	if err != nil {
		return nil, err
	}
	return fromStorageProps(p), nil
}

// FileStorageAdapter wraps storage.FileStorage for use as AdaptiveStorage.
type FileStorageAdapter struct {
	s *storage.FileStorage
}

// NewFileStorage creates a file-backed adaptive storage.
func NewFileStorage(filepath string) (*FileStorageAdapter, error) {
	s, err := storage.NewFileStorage(filepath)
	if err != nil {
		return nil, err
	}
	return &FileStorageAdapter{s: s}, nil
}

func (a *FileStorageAdapter) Save(id string, props *ElementProperties) error {
	return a.s.Save(id, toStorageProps(props))
}

func (a *FileStorageAdapter) Load(id string) (*ElementProperties, error) {
	p, err := a.s.Load(id)
	if err != nil {
		return nil, err
	}
	return fromStorageProps(p), nil
}

func toStorageProps(p *ElementProperties) *storage.ElementProperties {
	return &storage.ElementProperties{
		Tag:        p.Tag,
		Text:       p.Text,
		Attrs:      p.Attrs,
		Path:       p.Path,
		SiblingIdx: p.SiblingIdx,
		ParentTag:  p.ParentTag,
	}
}

func fromStorageProps(p *storage.ElementProperties) *ElementProperties {
	return &ElementProperties{
		Tag:        p.Tag,
		Text:       p.Text,
		Attrs:      p.Attrs,
		Path:       p.Path,
		SiblingIdx: p.SiblingIdx,
		ParentTag:  p.ParentTag,
	}
}
