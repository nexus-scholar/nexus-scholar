package discovery

import "sync"

// Registry is the replaceable provider set. Registration order is the default
// plan order, so previews and runs stay deterministic across restarts.
type Registry struct {
	mu        sync.RWMutex
	providers map[string]Provider
	order     []string
}

func NewRegistry(providers ...Provider) *Registry {
	registry := &Registry{providers: map[string]Provider{}}
	for _, provider := range providers {
		registry.Register(provider)
	}
	return registry
}

func (r *Registry) Register(provider Provider) {
	if provider == nil {
		return
	}
	key := provider.Describe().Key
	if key == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.providers[key]; !exists {
		r.order = append(r.order, key)
	}
	r.providers[key] = provider
}

func (r *Registry) Provider(key string) (Provider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	provider, ok := r.providers[key]
	return provider, ok
}

func (r *Registry) Keys() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]string(nil), r.order...)
}

// DefaultKeys is the implicit plan order: registered providers except the
// ones that opted out of default exposure. An explicit request may still name
// an opt-in provider. A registry with no default providers plans nothing until
// the caller chooses one.
func (r *Registry) DefaultKeys() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	keys := make([]string, 0, len(r.order))
	for _, key := range r.order {
		if r.providers[key].Describe().OptIn {
			continue
		}
		keys = append(keys, key)
	}
	return keys
}

// Descriptors reports every registered provider, including disabled ones, so
// callers can show what is configured without attempting a request.
func (r *Registry) Descriptors() []Descriptor {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Descriptor, 0, len(r.order))
	for _, key := range r.order {
		out = append(out, r.providers[key].Describe())
	}
	return out
}
