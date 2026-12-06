package main

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/state"
)

func TestContextCommandsAddAndAIRefactor(t *testing.T) {
	dir := t.TempDir()

	// `valete` sem argumentos em buffer não-TTY imprime help sem travar.
	helpOut, _, err := execute(t, dir)
	if err != nil || !strings.Contains(helpOut, "Usage:") {
		t.Fatalf("valete sem TTY deveria exibir help: err=%v out=%q", err, helpOut)
	}

	// `valete context init` cria os 3 arquivos; segunda chamada sem --force retorna exitUsage.
	out, _, err := execute(t, dir, "context", "init")
	if err != nil || !strings.Contains(out, "context.md") || !strings.Contains(out, "dev-context.md") || !strings.Contains(out, "qa-context.md") {
		t.Fatalf("context init inesperado: err=%v out=%q", err, out)
	}
	_, _, err = execute(t, dir, "context", "init")
	if err == nil || exitCodeFor(err) != exitUsage {
		t.Fatalf("esperava exitUsage sem --force, got %v", err)
	}

	// `context add` por papel e `context ai` com agente fake.
	if _, _, err := execute(t, dir, "context", "add", "--role", "dev", "Proibir variáveis globais"); err != nil {
		t.Fatalf("context add dev: %v", err)
	}
	if _, _, err := execute(t, dir, "context", "ai", "--role", "qa", "Validar estorno de pagamento"); err != nil {
		t.Fatalf("context ai qa: %v", err)
	}

	// `valete run` persiste sessão do QA e injeta contextos por papel.
	if _, _, err := execute(t, dir, "run", "--goal", "primeira entrega"); err != nil {
		t.Fatalf("run 1: %v", err)
	}
	store := state.NewFileStore(dir)
	sid, err := store.GetProjectQASession(context.Background(), "fake")
	if err != nil || sid == "" {
		t.Fatalf("ProjectQASession fake não salva após run: (%q, %v)", sid, err)
	}

	showDev, _, err := execute(t, dir, "context", "show", "--role", "dev")
	if err != nil || !strings.Contains(showDev, "Proibir variáveis globais") {
		t.Fatalf("context show dev inesperado: err=%v out=%q", err, showDev)
	}
	showQA, _, err := execute(t, dir, "context", "show", "--role", "qa")
	if err != nil || !strings.Contains(showQA, "Validar estorno de pagamento") || !strings.Contains(showQA, "fake="+sid) {
		t.Fatalf("context show qa inesperado: err=%v out=%q", err, showQA)
	}

	// `--fresh-qa` e `context reset-qa`.
	if _, _, err := execute(t, dir, "run", "--fresh-qa", "--goal", "isolada"); err != nil {
		t.Fatalf("run --fresh-qa: %v", err)
	}
	if _, _, err := execute(t, dir, "context", "reset-qa", "--agent", "fake"); err != nil {
		t.Fatalf("context reset-qa: %v", err)
	}
	if sidAfter, _ := store.GetProjectQASession(context.Background(), "fake"); sidAfter != "" {
		t.Fatalf("sessão deveria estar vazia após reset-qa, obteve %q", sidAfter)
	}
}

func TestHomeHubAutoBootstrapsResumesAndEditsContext(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	// Simula tarefa anterior interrompida no repositório.
	store := state.NewFileStore(dir)
	if err := store.Save(ctx, state.Task{
		ID:        "task-pendente-1",
		Goal:      "implementar webhook",
		Status:    state.StatusFailed,
		UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Save task: %v", err)
	}

	// `loadHubSnapshot` cria automaticamente os 3 arquivos de contexto e detecta a tarefa pendente.
	snap, err := loadHubSnapshot(ctx, dir)
	if err != nil {
		t.Fatalf("loadHubSnapshot: %v", err)
	}
	if snap.resumable == nil || snap.resumable.ID != "task-pendente-1" {
		t.Fatalf("esperava tarefa pendente detectada, got %+v", snap.resumable)
	}
	h := handoff.New(dir)
	for _, sc := range []string{handoff.ContextProject, handoff.ContextDev, handoff.ContextQA} {
		if txt, _ := h.ReadRoleContext(ctx, sc); strings.TrimSpace(txt) == "" {
			t.Fatalf("contexto %s não inicializado automaticamente", sc)
		}
	}

	m := newHomeModel(ctx, dir, defaultDeps(), snap)
	send := func(msg tea.Msg) tea.Cmd {
		next, cmd := m.Update(msg)
		m = next.(homeModel)
		return cmd
	}
	if !strings.Contains(m.View(), "Retomar tarefa pendente") {
		t.Fatalf("View principal sem opção de retomada:\n%s", m.View())
	}

	// Abre tela de contextos ('c'), muda para aba Dev (Tab), adiciona regra ('a') e refatora QA via IA ('r').
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	send(tea.KeyMsg{Type: tea.KeyTab}) // Dev
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	for _, r := range "usar interfaces" {
		send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	send(tea.KeyMsg{Type: tea.KeyEnter})
	devTxt, _ := h.ReadRoleContext(ctx, handoff.ContextDev)
	if !strings.Contains(devTxt, "usar interfaces") {
		t.Fatalf("regra não salva em dev-context.md: %q", devTxt)
	}

	send(tea.KeyMsg{Type: tea.KeyTab}) // QA
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	for _, r := range "cobrar teste de integracao" {
		send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	cmd := send(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("esperava cmd assíncrono de IA")
	}
	send(cmd())
	qaTxt, _ := h.ReadRoleContext(ctx, handoff.ContextQA)
	if !strings.Contains(qaTxt, "cobrar teste de integracao") {
		t.Fatalf("qa-context.md não atualizado via IA: %q", qaTxt)
	}

	// Volta ao menu (Esc) e seleciona item 0 (Retomar tarefa pendente).
	send(tea.KeyMsg{Type: tea.KeyEsc})
	send(tea.KeyMsg{Type: tea.KeyEnter})
	if m.chosen.kind != hubActionResume || m.chosen.taskID != "task-pendente-1" {
		t.Fatalf("ação escolhida = %+v, quer resume task-pendente-1", m.chosen)
	}
}

func TestHomeHubProfileSwitcherPreservesAllProfiles(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	if _, _, err := execute(t, dir, "configure", "--profile", "economico", "--dev", "fake", "--qa", "fake", "-y"); err != nil {
		t.Fatalf("configure economico: %v", err)
	}
	if _, _, err := execute(t, dir, "configure", "--profile", "desempenho", "--dev", "fake", "--qa", "fake", "--activate=false", "-y"); err != nil {
		t.Fatalf("configure desempenho: %v", err)
	}

	snap, err := loadHubSnapshot(ctx, dir)
	if err != nil {
		t.Fatalf("loadHubSnapshot: %v", err)
	}
	if len(snap.profiles) != 2 || snap.profileLabel != "economico" {
		t.Fatalf("snapshot inesperado: label=%q profiles=%+v", snap.profileLabel, snap.profiles)
	}

	m := newHomeModel(ctx, dir, defaultDeps(), snap)
	send := func(msg tea.Msg) {
		next, _ := m.Update(msg)
		m = next.(homeModel)
	}

	// Abre tela de perfis ('p') e seleciona "desempenho" (index 0 na ordem alfabética).
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	if !strings.Contains(m.View(), "desempenho") || !strings.Contains(m.View(), "economico") {
		t.Fatalf("tela de perfis sem ambos os perfis:\n%s", m.View())
	}
	send(tea.KeyMsg{Type: tea.KeyEnter})
	if m.snap.profileLabel != "desempenho" || len(m.snap.profiles) != 2 {
		t.Fatalf("esperava desempenho ativo mantendo 2 perfis, got label=%q profiles=%+v", m.snap.profileLabel, m.snap.profiles)
	}
}
