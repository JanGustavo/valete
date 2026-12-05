package agy

import (
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/agenttest"
)

// TestConformance valida o contrato do Agent usando o Runner fake e fixtures.
func TestConformance(t *testing.T) {
	raw := fixture(t, "stream_ok.ndjson")
	agenttest.RunConformance(t, func() agent.Agent {
		cfg := DefaultConfig()
		cfg.Runner = &fakeRunner{
			stdoutFn: func() io.ReadCloser {
				return io.NopCloser(strings.NewReader(raw))
			},
		}
		return New(cfg)
	})
}

// TestConformanceReal valida o contrato do Agent contra o agy real. Fica
// desligado por padrão porque consome cota; habilite com VALETE_AGY_E2E=1.
func TestConformanceReal(t *testing.T) {
	if os.Getenv("VALETE_AGY_E2E") != "1" {
		t.Skip("defina VALETE_AGY_E2E=1 para rodar contra o agy real (consome cota)")
	}

	agenttest.RunConformanceWithOptions(t, func() agent.Agent {
		cfg := DefaultConfig()
		cfg.Model = "gemini-4-hydrogen-low"
		return New(cfg)
	}, agenttest.Options{Timeout: 120 * time.Second})
}
