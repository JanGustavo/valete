package opencode

import (
	"context"
	"slices"
	"testing"
)

func TestInfoNoSubprocess(t *testing.T) {
	r := &fakeRunner{}
	a := newTestAgent(r, func(c *Config) {
		c.Model = "opencode/deepseek-v4.1-flash-free"
		c.Effort = "high"
	})

	info, err := a.Info(context.Background())
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	if info.Model != "opencode/deepseek-v4.1-flash-free" || info.Effort != "high" {
		t.Fatalf("info inesperado: %+v", info)
	}
	if r.callCount() != 0 {
		t.Fatalf("Info não deve executar o binário (chamadas=%d)", r.callCount())
	}
}

func TestListModelsFixture(t *testing.T) {
	r := &fakeRunner{stdout: fixture(t, "models.txt")}
	a := newTestAgent(r)

	models, err := a.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(models) != 7 {
		t.Fatalf("esperava 7 modelos, obtive %d: %+v", len(models), models)
	}
	if models[4].ID != "opencode/deepseek-v4.1-flash-free" || models[4].Provider != "opencode" || models[4].Name != "deepseek-v4.1-flash-free" {
		t.Fatalf("modelo deepseek inesperado: %+v", models[4])
	}
	if !slices.Equal(r.lastCall().args, []string{"models"}) {
		t.Fatalf("args inesperados: %q", r.lastCall().args)
	}
}

func TestListSessionsFixture(t *testing.T) {
	r := &fakeRunner{stdout: fixture(t, "sessions.json")}
	a := newTestAgent(r)

	sessions, err := a.ListSessions(context.Background(), 5)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(sessions) != 2 {
		t.Fatalf("esperava 2 sessões, obtive %d", len(sessions))
	}
	if sessions[0].ID != "ses_db3d64ff4ffeamxbs3wzXP7LWf" || sessions[0].Title != "Ler arquivo.txt e rodar pwd" {
		t.Fatalf("sessão 0 inesperada: %+v", sessions[0])
	}
	if sessions[0].Created.IsZero() || sessions[0].Updated.IsZero() {
		t.Fatalf("timestamps não convertidos: %+v", sessions[0])
	}
	wantArgs := []string{"session", "list", "--format", "json", "-n", "5"}
	if !slices.Equal(r.lastCall().args, wantArgs) {
		t.Fatalf("args inesperados: %q, quero %q", r.lastCall().args, wantArgs)
	}
}

func TestInfoAndListCancelContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a := newTestAgent(&fakeRunner{})
	if _, err := a.Info(ctx); err == nil {
		t.Fatal("Info com ctx cancelado deveria falhar")
	}
	if _, err := a.ListModels(ctx); err == nil {
		t.Fatal("ListModels com ctx cancelado deveria falhar")
	}
	if _, err := a.ListSessions(ctx, 0); err == nil {
		t.Fatal("ListSessions com ctx cancelado deveria falhar")
	}
}
