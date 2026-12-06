package opencode

import (
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/agenttest"
)

// TestConformance valida o contrato do Agent usando Runner fake e fixtures reais.
func TestConformance(t *testing.T) {
	raw := fixture(t, "stream_ok.ndjson")
	agenttest.RunConformance(t, func() agent.Agent {
		return newTestAgent(&fakeRunner{
			stdoutFn: func([]string) io.ReadCloser { return io.NopCloser(strings.NewReader(raw)) },
		})
	})
}

// TestConformanceV1 valida o contrato do Agent simulando OpenCode v1.x.
func TestConformanceV1(t *testing.T) {
	raw := fixture(t, "stream_v1_ok.ndjson")
	agenttest.RunConformance(t, func() agent.Agent {
		return newTestAgent(&fakeRunner{
			stdoutFn: func([]string) io.ReadCloser { return io.NopCloser(strings.NewReader(raw)) },
		}, func(c *Config) {
			c.MajorVersion = 1
		})
	})
}

// TestConformanceReal valida o contrato contra o opencode real. Fica desligado
// por padrão; habilite com VALETE_OPENCODE_E2E=1.
func TestConformanceReal(t *testing.T) {
	if os.Getenv("VALETE_OPENCODE_E2E") != "1" {
		t.Skip("defina VALETE_OPENCODE_E2E=1 para rodar contra o opencode real")
	}
	t.Setenv("VALETE_OPENCODE_E2E", "")

	workDir := t.TempDir()
	agenttest.RunConformanceWithOptions(t, func() agent.Agent {
		cfg := DefaultConfig()
		cfg.Model = os.Getenv("VALETE_OPENCODE_MODEL")
		if cfg.Model == "" {
			cfg.Model = "opencode/deepseek-v4.1-flash-free"
		}
		cfg.Mode = "plan"
		cfg.AllowRules = []string{}
		cfg.Archived = true
		cfg.WorkDir = workDir
		return New(cfg)
	}, agenttest.Options{Timeout: 120 * time.Second})
}
