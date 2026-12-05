package agenttest_test

import (
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/agenttest"
	"github.com/jangustavo/valete/internal/agent/fake"
)

// TestFakeAgentConformance garante que o FakeAgent cumpre o contrato e que
// a própria suíte roda de ponta a ponta.
func TestFakeAgentConformance(t *testing.T) {
	agenttest.RunConformance(t, func() agent.Agent {
		return fake.New(fake.Config{
			Replies: []fake.Reply{{Text: "ok"}},
		})
	})
}

func TestFakeAgentConformanceWithOptions(t *testing.T) {
	agenttest.RunConformanceWithOptions(t, func() agent.Agent {
		return fake.New(fake.Config{
			Replies: []fake.Reply{{Text: "ok"}},
			Delay:   50 * time.Millisecond,
		})
	}, agenttest.Options{Timeout: 5 * time.Second})
}
