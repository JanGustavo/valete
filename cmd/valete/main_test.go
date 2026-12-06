package main

import (
	"os"
	"testing"

	"github.com/jangustavo/valete/internal/notify"
)

// TestMain desliga as notificações de desktop do pacote inteiro: vários
// testes usam defaultDeps() e concluem tarefas falsas, e cada uma abria
// uma notificação real (o QA rodando `go test ./...` enchia a tela).
func TestMain(m *testing.M) {
	os.Setenv(notify.EnvDisable, "1")
	os.Exit(m.Run())
}
