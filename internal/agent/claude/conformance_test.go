package claude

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
		return newTestAgent(&fakeRunner{
			stdoutFn: func() io.ReadCloser { return io.NopCloser(strings.NewReader(raw)) },
		})
	})
}

// TestConformanceReal valida o contrato contra o claude real. Fica
// desligado por padrão porque consome cota; habilite com VALETE_CLAUDE_E2E=1.
func TestConformanceReal(t *testing.T) {
	if os.Getenv("VALETE_CLAUDE_E2E") != "1" {
		t.Skip("defina VALETE_CLAUDE_E2E=1 para rodar contra o claude real (consome cota)")
	}

	// O claude filho herda o ambiente: sem limpar a variável, um `go test`
	// rodado por ele dispararia este teste de novo, recursivamente.
	t.Setenv("VALETE_CLAUDE_E2E", "")

	// Diretório vazio, modo plan e nenhuma regra de Bash: o agente não tem
	// projeto para explorar nem como editar ou executar nada.
	workDir := t.TempDir()
	agenttest.RunConformanceWithOptions(t, func() agent.Agent {
		cfg := DefaultConfig()
		cfg.Model = "haiku"
		cfg.Mode = "plan"
		cfg.AllowRules = []string{}
		cfg.WorkDir = workDir
		return New(cfg)
	}, agenttest.Options{Timeout: 120 * time.Second})
}
