package engine

import (
	"fmt"
	"sort"
	"sync"

	"github.com/HesandaLiyanage/anchor"
)

// Registry maps (agentName, agentVersion) pairs to executable AgentHandlers.
type Registry struct {
	mu       sync.RWMutex
	handlers map[string]anchor.AgentHandler
}

// NewRegistry creates an empty agent Registry.
func NewRegistry() *Registry {
	return &Registry{
		handlers: make(map[string]anchor.AgentHandler),
	}
}

// Register binds an agent name and version to its handler.
func (r *Registry) Register(name, version string, handler anchor.AgentHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[registryKey(name, version)] = handler
}

// Lookup retrieves the handler for (name, version).
func (r *Registry) Lookup(name, version string) (anchor.AgentHandler, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	h, ok := r.handlers[registryKey(name, version)]
	if !ok {
		return nil, fmt.Errorf("agent %s@%s not registered", name, version)
	}
	return h, nil
}

// RegisteredKeys returns a sorted slice of "name@version" keys registered in this Registry.
func (r *Registry) RegisteredKeys() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	keys := make([]string, 0, len(r.handlers))
	for k := range r.handlers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func registryKey(name, version string) string {
	return name + "@" + version
}
