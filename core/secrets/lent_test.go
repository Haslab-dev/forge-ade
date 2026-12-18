package secrets

import (
	"errors"
	"testing"
)

type memStore struct {
	data map[string]string
	enc  bool
}

func (m *memStore) Get(k string) (string, error) {
	if v, ok := m.data[k]; ok {
		return v, nil
	}
	return "", ErrNotFound
}

func (m *memStore) Set(k, v string) error {
	if m.data == nil {
		m.data = map[string]string{}
	}
	m.data[k] = v
	return nil
}

func (m *memStore) Delete(k string) error {
	delete(m.data, k)
	return nil
}

func (m *memStore) Encrypted() bool { return m.enc }

func TestLentOverlayAndIsolation(t *testing.T) {
	base := &memStore{data: map[string]string{"bot/a/token": "base-tok", "global/key": "g1"}, enc: true}
	l := &Lent{Base: base}

	if !l.Encrypted() {
		t.Fatal("expected Encrypted() to reflect base store")
	}

	l.Lend("bot/a/", map[string]string{
		"bot/a/token":  "ephemeral-tok",
		"other/secret": "must-be-ignored",
	})

	// Overlay shadows base without mutating base.
	if v, err := l.Get("bot/a/token"); err != nil || v != "ephemeral-tok" {
		t.Fatalf("expected ephemeral-tok, got %q err=%v", v, err)
	}
	if v, _ := base.Get("bot/a/token"); v != "base-tok" {
		t.Fatalf("base store must not be mutated, got %q", v)
	}
	if _, err := l.Get("other/secret"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected out-of-prefix secret ignored, got err=%v", err)
	}
	if v, err := l.Get("global/key"); err != nil || v != "g1" {
		t.Fatalf("expected fallback to base store, got %q err=%v", v, err)
	}

	// Clear removes ephemeral overlay and restores base view.
	l.Clear("bot/a/")
	if v, err := l.Get("bot/a/token"); err != nil || v != "base-tok" {
		t.Fatalf("expected fallback to base-tok after Clear, got %q err=%v", v, err)
	}
}
