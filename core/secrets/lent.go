// Package secrets provides an ephemeral in-memory credential overlay so remote
// or automated agent runs can borrow scoped secrets without persisting them.
package secrets

import (
	"errors"
	"maps"
	"strings"
	"sync"
)

// ErrNotFound is returned when a requested secret does not exist.
var ErrNotFound = errors.New("secret not found")

// Store defines the minimal secret persistence contract.
type Store interface {
	Get(item string) (string, error)
	Set(item, value string) error
	Delete(item string) error
	Encrypted() bool
}

// Lent wraps an optional Base store with an in-memory-only overlay for secrets
// temporarily lent to a session, bot, or remote run. Lent values are never
// written to Base, disk, or logs, and disappear when cleared or stopped.
type Lent struct {
	Base Store

	mu    sync.Mutex
	items map[string]string
}

// Lend replaces all ephemeral items sharing prefix with items matching prefix.
func (l *Lent) Lend(prefix string, items map[string]string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.items == nil {
		l.items = make(map[string]string)
	}
	maps.DeleteFunc(l.items, func(k, _ string) bool { return strings.HasPrefix(k, prefix) })
	for k, v := range items {
		if strings.HasPrefix(k, prefix) {
			l.items[k] = v
		}
	}
}

// Clear removes every ephemeral secret under prefix.
func (l *Lent) Clear(prefix string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	maps.DeleteFunc(l.items, func(k, _ string) bool { return strings.HasPrefix(k, prefix) })
}

// Get checks the ephemeral in-memory overlay first, then falls back to Base.
func (l *Lent) Get(item string) (string, error) {
	l.mu.Lock()
	v, ok := l.items[item]
	l.mu.Unlock()
	if ok {
		return v, nil
	}
	if l.Base == nil {
		return "", ErrNotFound
	}
	return l.Base.Get(item)
}

// Set delegates persistent writes directly to Base (never writing lent secrets).
func (l *Lent) Set(item, value string) error {
	if l.Base == nil {
		return ErrNotFound
	}
	return l.Base.Set(item, value)
}

// Delete removes item from Base when present.
func (l *Lent) Delete(item string) error {
	if l.Base == nil {
		return nil
	}
	return l.Base.Delete(item)
}

// Encrypted reports whether the underlying Base store is encrypted.
func (l *Lent) Encrypted() bool {
	return l.Base != nil && l.Base.Encrypted()
}
