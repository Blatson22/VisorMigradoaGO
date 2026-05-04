package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"visorpdf/internal/models"
)

// ErrNotFound is returned when a document id does not exist.
var ErrNotFound = errors.New("document not found")

type persisted struct {
	NextID    int64             `json:"next_id"`
	Documents []models.Document `json:"documents"`
}

// JSONStore keeps document metadata in a JSON file (single-node deployments).
type JSONStore struct {
	mu   sync.Mutex
	path string
	data persisted
}

// OpenJSON opens or creates a JSON-backed metadata store.
func OpenJSON(path string) (*JSONStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	s := &JSONStore{path: path}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	if len(b) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(b, &s.data); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *JSONStore) saveLocked() error {
	tmp := s.path + ".tmp"
	b, err := json.MarshalIndent(&s.data, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *JSONStore) Close() error { return nil }

func (s *JSONStore) ListDocuments(ctx context.Context) ([]models.Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]models.Document, len(s.data.Documents))
	copy(out, s.data.Documents)
	return out, nil
}

func (s *JSONStore) InsertDocument(ctx context.Context, d models.Document) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.NextID++
	id := s.data.NextID
	d.ID = id
	s.data.Documents = append([]models.Document{d}, s.data.Documents...)
	if err := s.saveLocked(); err != nil {
		return 0, err
	}
	return id, nil
}

func (s *JSONStore) GetDocument(ctx context.Context, id int64) (models.Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.data.Documents {
		if d.ID == id {
			return d, nil
		}
	}
	return models.Document{}, ErrNotFound
}

func (s *JSONStore) DeleteDocument(ctx context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, d := range s.data.Documents {
		if d.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrNotFound
	}
	s.data.Documents = append(s.data.Documents[:idx], s.data.Documents[idx+1:]...)
	return s.saveLocked()
}

