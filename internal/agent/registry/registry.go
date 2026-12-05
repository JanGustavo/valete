// Package registry mapeia nomes de agentes para factories, permitindo que
// adapters novos sejam registrados sem alterar o orquestrador.
package registry

import (
	"fmt"
	"sort"
	"sync"

	"github.com/jangustavo/valete/internal/agent"
)

// Factory cria uma nova instância de agente.
type Factory func() (agent.Agent, error)

// Registry é um mapa concorrente nome->factory.
type Registry struct {
	mu        sync.RWMutex
	factories map[string]Factory
}

// New cria um Registry vazio.
func New() *Registry {
	return &Registry{factories: make(map[string]Factory)}
}

// Register adiciona um agente ao registro.
func (r *Registry) Register(name string, factory Factory) error {
	if name == "" {
		return fmt.Errorf("registry: registrar: nome vazio")
	}
	if factory == nil {
		return fmt.Errorf("registry: registrar %q: factory nula", name)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.factories[name]; exists {
		return fmt.Errorf("registry: registrar %q: já registrado", name)
	}
	r.factories[name] = factory
	return nil
}

// New cria o agente registrado com o nome informado.
func (r *Registry) New(name string) (agent.Agent, error) {
	r.mu.RLock()
	factory, ok := r.factories[name]
	r.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("registry: agente %q não registrado", name)
	}

	a, err := factory()
	if err != nil {
		return nil, fmt.Errorf("registry: criar agente %q: %w", name, err)
	}
	if a == nil {
		return nil, fmt.Errorf("registry: criar agente %q: factory devolveu nil", name)
	}
	return a, nil
}

// Names devolve os nomes registrados em ordem alfabética.
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	names := make([]string, 0, len(r.factories))
	for name := range r.factories {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
