package storage_test

import (
	"os"
	"testing"

	"github.com/mrkayhyun/goscrape/pkg/storage"
)

// --- MemoryStorage Tests ---

func TestMemoryStorage_SaveAndLoad(t *testing.T) {
	s := storage.NewMemoryStorage()
	props := &storage.ElementProperties{
		Tag:        "div",
		Text:       "Hello",
		Attrs:      map[string]string{"class": "main"},
		Path:       "html > body > div",
		SiblingIdx: 1,
		ParentTag:  "body",
	}

	if err := s.Save("elem1", props); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := s.Load("elem1")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Tag != props.Tag {
		t.Errorf("Tag: want %q got %q", props.Tag, loaded.Tag)
	}
	if loaded.Text != props.Text {
		t.Errorf("Text: want %q got %q", props.Text, loaded.Text)
	}
	if loaded.Attrs["class"] != props.Attrs["class"] {
		t.Errorf("Attrs.class: want %q got %q", props.Attrs["class"], loaded.Attrs["class"])
	}
	if loaded.Path != props.Path {
		t.Errorf("Path: want %q got %q", props.Path, loaded.Path)
	}
	if loaded.SiblingIdx != props.SiblingIdx {
		t.Errorf("SiblingIdx: want %d got %d", props.SiblingIdx, loaded.SiblingIdx)
	}
	if loaded.ParentTag != props.ParentTag {
		t.Errorf("ParentTag: want %q got %q", props.ParentTag, loaded.ParentTag)
	}
}

func TestMemoryStorage_LoadMissing(t *testing.T) {
	s := storage.NewMemoryStorage()
	_, err := s.Load("nonexistent")
	if err == nil {
		t.Fatal("expected error for missing key")
	}
}

func TestMemoryStorage_Delete(t *testing.T) {
	s := storage.NewMemoryStorage()
	props := &storage.ElementProperties{Tag: "p", Text: "test"}
	s.Save("elem", props)
	s.Delete("elem")
	_, err := s.Load("elem")
	if err == nil {
		t.Fatal("expected error after delete")
	}
}

func TestMemoryStorage_Overwrite(t *testing.T) {
	s := storage.NewMemoryStorage()
	s.Save("id", &storage.ElementProperties{Tag: "div", Text: "first"})
	s.Save("id", &storage.ElementProperties{Tag: "span", Text: "second"})

	loaded, err := s.Load("id")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Tag != "span" {
		t.Errorf("expected overwrite: want span got %q", loaded.Tag)
	}
}

// --- FileStorage Tests ---

func TestFileStorage_SaveAndLoad(t *testing.T) {
	f, err := os.CreateTemp("", "storage_test_*.json")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	defer os.Remove(f.Name())

	fs, err := storage.NewFileStorage(f.Name())
	if err != nil {
		t.Fatalf("NewFileStorage: %v", err)
	}

	props := &storage.ElementProperties{
		Tag:        "a",
		Text:       "link",
		Attrs:      map[string]string{"href": "https://example.com"},
		Path:       "html > body > a",
		SiblingIdx: 0,
		ParentTag:  "body",
	}

	if err := fs.Save("link1", props); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := fs.Load("link1")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Tag != props.Tag {
		t.Errorf("Tag: want %q got %q", props.Tag, loaded.Tag)
	}
	if loaded.Attrs["href"] != props.Attrs["href"] {
		t.Errorf("Attrs.href: want %q got %q", props.Attrs["href"], loaded.Attrs["href"])
	}
}

func TestFileStorage_Persistence(t *testing.T) {
	f, err := os.CreateTemp("", "storage_persist_*.json")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	defer os.Remove(f.Name())

	// Write with first instance
	fs1, err := storage.NewFileStorage(f.Name())
	if err != nil {
		t.Fatalf("NewFileStorage: %v", err)
	}
	fs1.Save("k", &storage.ElementProperties{Tag: "h1", Text: "title"})

	// Read with second instance (simulates restart)
	fs2, err := storage.NewFileStorage(f.Name())
	if err != nil {
		t.Fatalf("NewFileStorage reload: %v", err)
	}
	loaded, err := fs2.Load("k")
	if err != nil {
		t.Fatalf("Load after reload: %v", err)
	}
	if loaded.Tag != "h1" {
		t.Errorf("want h1 got %q", loaded.Tag)
	}
}

func TestFileStorage_LoadMissing(t *testing.T) {
	f, err := os.CreateTemp("", "storage_missing_*.json")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	defer os.Remove(f.Name())

	fs, _ := storage.NewFileStorage(f.Name())
	_, err = fs.Load("nope")
	if err == nil {
		t.Fatal("expected error for missing key")
	}
}

func TestFileStorage_Delete(t *testing.T) {
	f, err := os.CreateTemp("", "storage_del_*.json")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	defer os.Remove(f.Name())

	fs, _ := storage.NewFileStorage(f.Name())
	fs.Save("x", &storage.ElementProperties{Tag: "div"})
	fs.Delete("x")
	_, err = fs.Load("x")
	if err == nil {
		t.Fatal("expected error after delete")
	}
}

func TestFileStorage_NewFile(t *testing.T) {
	tmpFile := os.TempDir() + "/goscrape_newfile_test.json"
	defer os.Remove(tmpFile)

	fs, err := storage.NewFileStorage(tmpFile)
	if err != nil {
		t.Fatalf("NewFileStorage on new file: %v", err)
	}
	fs.Save("new", &storage.ElementProperties{Tag: "p"})

	loaded, err := fs.Load("new")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Tag != "p" {
		t.Errorf("want p got %q", loaded.Tag)
	}
}
