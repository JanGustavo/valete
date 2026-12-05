package registry

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/fake"
)

func TestRegisterAndNew(t *testing.T) {
	r := New()
	err := r.Register("fake", func() (agent.Agent, error) {
		return fake.New(fake.Config{}), nil
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	a, err := r.New("fake")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if a.Name() != "fake" {
		t.Fatalf("Name = %q, quer %q", a.Name(), "fake")
	}
}

func TestRegisterErrors(t *testing.T) {
	r := New()
	factory := func() (agent.Agent, error) { return fake.New(fake.Config{}), nil }

	if err := r.Register("", factory); err == nil {
		t.Fatal("Register com nome vazio: erro esperado")
	}
	if err := r.Register("fake", nil); err == nil {
		t.Fatal("Register com factory nil: erro esperado")
	}
	if err := r.Register("fake", factory); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := r.Register("fake", factory); err == nil {
		t.Fatal("Register duplicado: erro esperado")
	}
}

func TestNewErrors(t *testing.T) {
	r := New()
	if _, err := r.New("ausente"); err == nil {
		t.Fatal("New de agente ausente: erro esperado")
	}

	want := errors.New("falha na factory")
	if err := r.Register("quebrado", func() (agent.Agent, error) {
		return nil, want
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, err := r.New("quebrado"); !errors.Is(err, want) {
		t.Fatalf("New: err = %v, quer embrulhar %v", err, want)
	}

	if err := r.Register("nulo", func() (agent.Agent, error) {
		return nil, nil
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, err := r.New("nulo"); err == nil {
		t.Fatal("New com factory nula: erro esperado")
	}
}

func TestNames(t *testing.T) {
	r := New()
	for _, name := range []string{"zeta", "alfa", "meio"} {
		name := name
		if err := r.Register(name, func() (agent.Agent, error) {
			return fake.New(fake.Config{Name: name}), nil
		}); err != nil {
			t.Fatalf("Register(%s): %v", name, err)
		}
	}

	want := []string{"alfa", "meio", "zeta"}
	if got := r.Names(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Names = %#v, quer %#v", got, want)
	}
}
