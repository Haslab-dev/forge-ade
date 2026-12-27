package automations

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/hasdev/forge-ade/core/fsutil"
)

// SecretsStore persists automation secret values in automation-secrets.json
// with 0600 permissions. Values are never exposed back to AI agents.
type SecretsStore struct {
	mu   sync.RWMutex
	path string
	data map[string]string
}

func NewSecretsStore(dataDir string) *SecretsStore {
	s := &SecretsStore{
		path: filepath.Join(dataDir, "automation-secrets.json"),
		data: make(map[string]string),
	}
	raw, err := os.ReadFile(s.path)
	if err == nil {
		_ = json.Unmarshal(raw, &s.data)
	}
	if s.data == nil {
		s.data = make(map[string]string)
	}
	return s
}

func (s *SecretsStore) Set(name, value string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[name] = value
	return s.persistLocked()
}

func (s *SecretsStore) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, name)
	return s.persistLocked()
}

func (s *SecretsStore) Has(name string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.data[name]
	return ok
}

func (s *SecretsStore) ListKeys() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	keys := make([]string, 0, len(s.data))
	for k := range s.data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (s *SecretsStore) persistLocked() error {
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(s.path, b, 0o600)
}
