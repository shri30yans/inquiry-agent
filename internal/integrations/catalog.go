// Package integrations contains shared machinery for channel adapters.
//
// Channel contracts stay in their channel packages: an email message and a
// WhatsApp message are not the same thing. This package only owns adapter
// identity, registration and discovery so every channel does not reimplement
// those mechanics.
package integrations

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Adapter is the common identity every concrete channel adapter exposes.
type Adapter interface {
	Channel() string
	Provider() string
}

// Factory creates a provider adapter from channel-owned dependencies.
type Factory[P Adapter, D any] func(D) (P, error)

var (
	ErrUnknownProvider = errors.New("integrations: unknown provider")
	ErrNotImplemented  = errors.New("integrations: provider is not implemented")
)

// Catalog is a concurrency-safe registry for one channel's provider adapters.
// The capability type is chosen by the channel, preserving useful type safety
// without duplicating registration and lookup code.
type Catalog[P Adapter, D any, C any] struct {
	channel string
	mu      sync.RWMutex
	known   map[string]C
	factory map[string]Factory[P, D]
}

// NewCatalog creates an empty provider catalog for channel.
func NewCatalog[P Adapter, D any, C any](channel string) *Catalog[P, D, C] {
	return &Catalog[P, D, C]{
		channel: strings.TrimSpace(channel),
		known:   make(map[string]C),
		factory: make(map[string]Factory[P, D]),
	}
}

// Declare adds a known provider that may not have an implementation linked in
// this binary. This is useful for honest capability display without pretending
// that a connection can be made.
func (c *Catalog[P, D, C]) Declare(name string, capabilities C) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("integrations: provider name is required")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.known[name]; exists {
		return fmt.Errorf("integrations: provider %q is already declared", name)
	}
	c.known[name] = capabilities
	return nil
}

// Register makes factory available for name. Provider metadata is declared
// separately so a test or a custom build can wire a provider without changing
// the built-in capability list. Registering the same implementation twice is
// an error.
func (c *Catalog[P, D, C]) Register(name string, factory Factory[P, D]) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("integrations: provider name is required")
	}
	if factory == nil {
		return fmt.Errorf("integrations: provider %q has a nil factory", name)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.factory[name]; exists {
		return fmt.Errorf("integrations: provider %q is already registered", name)
	}
	c.factory[name] = factory
	return nil
}

// New constructs and validates the named provider. Constructors run outside
// the catalog lock, so provider setup cannot block unrelated lookups.
func (c *Catalog[P, D, C]) New(name string, deps D) (P, error) {
	var zero P
	c.mu.RLock()
	factory, implemented := c.factory[name]
	_, known := c.known[name]
	c.mu.RUnlock()
	if !known && !implemented {
		return zero, fmt.Errorf("%w: %q (known: %s)", ErrUnknownProvider, name, strings.Join(c.Names(), ", "))
	}
	if !implemented {
		return zero, fmt.Errorf("%w: %q", ErrNotImplemented, name)
	}

	adapter, err := factory(deps)
	if err != nil {
		return zero, fmt.Errorf("integrations: build %s provider %q: %w", c.channel, name, err)
	}
	if any(adapter) == nil {
		return zero, fmt.Errorf("integrations: factory for %q returned a nil adapter", name)
	}
	if adapter.Provider() != name || adapter.Channel() != c.channel {
		return zero, fmt.Errorf("integrations: factory for %q returned %s/%s", name, adapter.Channel(), adapter.Provider())
	}
	return adapter, nil
}

// Capabilities returns the channel-specific capability value for a known name.
func (c *Catalog[P, D, C]) Capabilities(name string) (C, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	capabilities, ok := c.known[name]
	return capabilities, ok
}

// IsKnown reports whether a provider is declared, whether or not it is wired.
func (c *Catalog[P, D, C]) IsKnown(name string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	_, ok := c.known[name]
	return ok
}

// Names returns known providers in stable order.
func (c *Catalog[P, D, C]) Names() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	names := make([]string, 0, len(c.known))
	for name := range c.known {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// RegisteredNames returns only providers with factories in this binary.
func (c *Catalog[P, D, C]) RegisteredNames() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	names := make([]string, 0, len(c.factory))
	for name := range c.factory {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
