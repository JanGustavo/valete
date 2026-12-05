package agy

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// replayedRunner devolve uma leitura nova da fixture a cada Start.
func replayedRunner(t *testing.T, name string) *fakeRunner {
	t.Helper()
	content := fixture(t, name)
	return &fakeRunner{stdoutFn: func() io.ReadCloser {
		return io.NopCloser(strings.NewReader(content))
	}}
}

func TestInfoFromUsageFixture(t *testing.T) {
	runner := replayedRunner(t, "usage.json")
	a := &Agent{
		runner:  runner,
		model:   "gemini-4-hydrogen-low",
		effort:  "low",
		workDir: "/proj",
	}

	info, err := a.Info(context.Background())
	if err != nil {
		t.Fatalf("Info: %v", err)
	}

	if info.Model != "gemini-4-hydrogen-low" || info.Effort != "low" {
		t.Fatalf("model/effort = %q/%q, quer os da config", info.Model, info.Effort)
	}
	if len(info.Quota) != 4 {
		t.Fatalf("quota = %d linhas, quer 4: %+v", len(info.Quota), info.Quota)
	}

	wantWeekly, _ := time.Parse(time.RFC3339, "2026-12-12T13:40:47Z")
	wantFiveHour, _ := time.Parse(time.RFC3339, "2026-12-05T18:40:47Z")
	want := []agent.QuotaLine{
		{Group: "Gemini Models", Window: "weekly", RemainingPct: 99, ResetsAt: wantWeekly},
		{Group: "Gemini Models", Window: "5h", RemainingPct: 99, ResetsAt: wantFiveHour},
		{Group: "Claude and GPT models", Window: "weekly", RemainingPct: 100},
		{Group: "Claude and GPT models", Window: "5h", RemainingPct: 100},
	}
	for i, line := range want {
		got := info.Quota[i]
		if got.Group != line.Group || got.Window != line.Window || got.RemainingPct != line.RemainingPct {
			t.Fatalf("quota[%d] = %+v, quer %+v", i, got, line)
		}
		if line.ResetsAt.IsZero() {
			if !got.ResetsAt.IsZero() {
				t.Fatalf("quota[%d].ResetsAt = %s, quer zero", i, got.ResetsAt)
			}
			continue
		}
		if !got.ResetsAt.Equal(line.ResetsAt) {
			t.Fatalf("quota[%d].ResetsAt = %s, quer %s", i, got.ResetsAt, line.ResetsAt)
		}
	}

	wantArgs := []string{"usage", "--output-format", "json"}
	if !reflect.DeepEqual(runner.args, wantArgs) {
		t.Fatalf("args = %#v, quer %#v", runner.args, wantArgs)
	}
	if runner.dir != "/proj" {
		t.Fatalf("workDir = %q, quer %q", runner.dir, "/proj")
	}
}

func TestInfoCache(t *testing.T) {
	runner := replayedRunner(t, "usage.json")
	a := &Agent{runner: runner}
	ctx := context.Background()

	if _, err := a.Info(ctx); err != nil {
		t.Fatalf("Info 1: %v", err)
	}
	if _, err := a.Info(ctx); err != nil {
		t.Fatalf("Info 2: %v", err)
	}
	if runner.calls != 1 {
		t.Fatalf("chamadas do runner = %d, quer 1 (cache de 30s)", runner.calls)
	}

	a.mu.Lock()
	a.cachedAt = time.Now().Add(-infoCacheTTL - time.Second)
	a.mu.Unlock()

	if _, err := a.Info(ctx); err != nil {
		t.Fatalf("Info após TTL: %v", err)
	}
	if runner.calls != 2 {
		t.Fatalf("chamadas do runner = %d, quer 2 após expirar o cache", runner.calls)
	}
}

func TestInfoWithoutCommandData(t *testing.T) {
	tests := map[string]string{
		"sem command": `{"status":"SUCCESS"}`,
		"sem data":    `{"status":"SUCCESS","command":{}}`,
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			a := &Agent{runner: &fakeRunner{stdout: io.NopCloser(strings.NewReader(body))}}
			if _, err := a.Info(context.Background()); err == nil || !strings.Contains(err.Error(), "command.data") {
				t.Fatalf("err = %v, quer erro mencionando command.data", err)
			}
		})
	}
}

func TestInfoInvalidJSON(t *testing.T) {
	a := &Agent{runner: &fakeRunner{stdout: io.NopCloser(strings.NewReader("{"))}}
	if _, err := a.Info(context.Background()); err == nil {
		t.Fatal("JSON inválido: erro esperado")
	}
}

func TestInfoInvalidResetTime(t *testing.T) {
	body := `{"command":{"data":{"groups":[{"name":"G","buckets":[{"window":"weekly","remaining_fraction":0.5,"reset_time":"ontem"}]}]}}}`
	a := &Agent{runner: &fakeRunner{stdout: io.NopCloser(strings.NewReader(body))}}
	if _, err := a.Info(context.Background()); err == nil || !strings.Contains(err.Error(), "reset_time") {
		t.Fatalf("err = %v, quer erro de reset_time", err)
	}
}

func TestInfoRunnerFailure(t *testing.T) {
	a := &Agent{runner: &fakeRunner{startErr: io.ErrClosedPipe}}
	if _, err := a.Info(context.Background()); err == nil {
		t.Fatal("falha do runner: erro esperado")
	}
}

func TestInfoNonZeroExit(t *testing.T) {
	a := &Agent{runner: &fakeRunner{
		stdout: io.NopCloser(strings.NewReader("")),
		wait:   func() (int, string, error) { return 3, "AGY_ERROR: cota indisponível", nil },
	}}
	if _, err := a.Info(context.Background()); err == nil || !strings.Contains(err.Error(), "cota indisponível") {
		t.Fatalf("err = %v, quer erro com o stderr", err)
	}
}

func TestInfoCancelledContext(t *testing.T) {
	runner := replayedRunner(t, "usage.json")
	a := &Agent{runner: runner}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := a.Info(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, quer context.Canceled", err)
	}
	if runner.calls != 0 {
		t.Fatalf("runner chamado %d vezes com ctx cancelado, quer 0", runner.calls)
	}
}

func TestListModels(t *testing.T) {
	runner := replayedRunner(t, "models.txt")
	a := &Agent{runner: runner}

	models, err := a.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(models) != 20 {
		t.Fatalf("modelos = %d, quer 20", len(models))
	}
	if models[0].ID != "gemini-4-neon-high" || models[0].Name != "Gemini 4 Neon (High)" {
		t.Fatalf("primeiro modelo = %+v", models[0])
	}
	last := models[len(models)-1]
	if last.ID != "claude-sonnet-5-5-high" || last.Name != "Claude Sonnet 5.5 (High)" {
		t.Fatalf("último modelo = %+v", last)
	}
	if !reflect.DeepEqual(runner.args, []string{"models"}) {
		t.Fatalf("args = %#v, quer [models]", runner.args)
	}
}

func TestParseModelsFallback(t *testing.T) {
	models := parseModels([]byte("id-a  Nome A\nid-b\tNome B\nsolo\n"))
	want := []ModelInfo{
		{ID: "id-a", Name: "Nome A"},
		{ID: "id-b", Name: "Nome B"},
		{ID: "solo", Name: ""},
	}
	if !reflect.DeepEqual(models, want) {
		t.Fatalf("models = %#v, quer %#v", models, want)
	}
}

func TestInfoInfersEffortFromModel(t *testing.T) {
	runner := replayedRunner(t, "usage.json")
	a := &Agent{runner: runner, model: "claude-sonnet-5-5-low"}

	info, err := a.Info(context.Background())
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	if info.Effort != "low" {
		t.Fatalf("info.Effort = %q, quer low", info.Effort)
	}
}
