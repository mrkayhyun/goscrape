// Package proxy provides proxy rotation strategies for web scraping.
package proxy

import (
	"math/rand"
	"sync"
	"sync/atomic"
)

// Strategy defines how proxies are selected.
type Strategy int

const (
	// RoundRobin cycles through proxies in order.
	RoundRobin Strategy = iota
	// Random selects a proxy randomly.
	Random
	// Sticky always uses the first proxy.
	Sticky
)

// Rotator manages a pool of proxies and selects them based on a strategy.
type Rotator struct {
	proxies  []string
	strategy Strategy
	mu       sync.Mutex
	counter  atomic.Uint64
}

// New creates a new Rotator with the given proxies and strategy.
func New(proxies []string, strategy Strategy) *Rotator {
	return &Rotator{
		proxies:  proxies,
		strategy: strategy,
	}
}

// Next returns the next proxy URL based on the configured strategy.
// Returns empty string if no proxies are configured.
func (r *Rotator) Next() string {
	if len(r.proxies) == 0 {
		return ""
	}

	switch r.strategy {
	case Random:
		r.mu.Lock()
		p := r.proxies[rand.Intn(len(r.proxies))] //nolint:gosec
		r.mu.Unlock()
		return p
	case Sticky:
		return r.proxies[0]
	default: // RoundRobin
		idx := r.counter.Add(1) - 1
		return r.proxies[idx%uint64(len(r.proxies))]
	}
}

// Add adds a proxy to the pool.
func (r *Rotator) Add(proxy string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.proxies = append(r.proxies, proxy)
}

// Remove removes a proxy from the pool.
func (r *Rotator) Remove(proxy string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	filtered := r.proxies[:0]
	for _, p := range r.proxies {
		if p != proxy {
			filtered = append(filtered, p)
		}
	}
	r.proxies = filtered
}

// Len returns the number of proxies in the pool.
func (r *Rotator) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.proxies)
}
