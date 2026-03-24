package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

type Store struct {
	filePath string
	mu       sync.Mutex
}

func NewStore(filePath string) *Store {
	return &Store{filePath: filePath}
}

func (s *Store) ReadLinks() ([]Link, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readLinksUnlocked()
}

func (s *Store) WriteLinks(links []Link) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	dir := filepath.Dir(s.filePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(links, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp := s.filePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.filePath)
}

func (s *Store) ReadRawBackup() ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []byte("[]\n"), nil
		}
		return nil, err
	}
	if len(raw) == 0 {
		return []byte("[]\n"), nil
	}
	return raw, nil
}

func (s *Store) readLinksUnlocked() ([]Link, error) {
	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Link{}, nil
		}
		return nil, err
	}
	if len(raw) == 0 {
		return []Link{}, nil
	}
	var links []Link
	if err := json.Unmarshal(raw, &links); err != nil {
		// Keep PHP behavior: invalid JSON treated as empty list.
		return []Link{}, nil
	}
	if links == nil {
		links = []Link{}
	}
	return links, nil
}
