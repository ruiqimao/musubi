package source

import (
	"fmt"
	"slices"
)

// Registry holds the configured upstream sources, populated at startup.
type Registry struct {
	ids     []string
	clients map[string]Source
}

func NewRegistry() *Registry {
	return &Registry{clients: map[string]Source{}}
}

func (r *Registry) Register(id string, s Source) error {
	if _, dup := r.clients[id]; dup {
		return fmt.Errorf("duplicate source id %q", id)
	}
	r.ids = append(r.ids, id)
	r.clients[id] = s
	return nil
}

func (r *Registry) Get(id string) (Source, bool) {
	s, ok := r.clients[id]
	return s, ok
}

func (r *Registry) IDs() []string {
	return slices.Clone(r.ids)
}
