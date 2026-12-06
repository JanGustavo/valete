package claude

import (
	"context"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

func TestInfoBeforeAnyTurn(t *testing.T) {
	runner := &fakeRunner{}
	a := newTestAgent(runner, func(c *Config) { c.Model = "opus"; c.Effort = "high" })

	info, err := a.Info(context.Background())
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	if info.Model != "opus" || info.Effort != "high" || info.Quota != nil {
		t.Fatalf("info = %+v, quer opus/high sem cota", info)
	}
	if runner.calls != 0 {
		t.Fatalf("Info não deve executar o binário (chamadas = %d)", runner.calls)
	}
}

func TestInfoAfterTurnHasModelAndQuota(t *testing.T) {
	a := newTestAgent(streamRunner(t, "stream_ok.ndjson"))
	send(t, a, agent.Request{Prompt: "x"})

	info, err := a.Info(context.Background())
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	if info.Model != "claude-haiku-5-5" {
		t.Fatalf("modelo = %q, quer o anunciado no init", info.Model)
	}
	want := []agent.QuotaLine{
		{Group: QuotaGroup, Window: "5h", RemainingPct: 95, ResetsAt: time.Unix(1796523000, 0).UTC()},
		{Group: QuotaGroup, Window: "weekly", RemainingPct: 19, ResetsAt: time.Unix(1796828400, 0).UTC()},
	}
	if len(info.Quota) != len(want) {
		t.Fatalf("cota = %+v, quer %+v", info.Quota, want)
	}
	for i := range want {
		if info.Quota[i] != want[i] {
			t.Fatalf("cota[%d] = %+v, quer %+v", i, info.Quota[i], want[i])
		}
	}

	// A cópia devolvida não pode alterar o estado interno.
	info.Quota[0].RemainingPct = 0
	again, _ := a.Info(context.Background())
	if again.Quota[0].RemainingPct != 95 {
		t.Fatalf("Info expôs o slice interno")
	}
}

func TestInfoCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := newTestAgent(&fakeRunner{}).Info(ctx); err == nil {
		t.Fatal("Info com ctx cancelado deveria falhar")
	}
}

func TestToUsageAndRemainingPct(t *testing.T) {
	if toUsage(nil) != nil {
		t.Fatal("toUsage(nil) deveria ser nil")
	}
	u := &wireUsage{InputTokens: 10, CacheCreationTokens: 5, CacheReadTokens: 100, OutputTokens: 7}
	u.OutputDetails.ThinkingTokens = 3
	got := *toUsage(u)
	want := agent.Usage{Input: 15, Output: 7, Thinking: 3, CacheRead: 100, Total: 122}
	if got != want {
		t.Fatalf("toUsage = %+v, quer %+v", got, want)
	}
	for in, want := range map[float64]int{0: 100, 1: 0, 1.5: 0, -0.2: 100, 0.333: 67} {
		if got := remainingPct(in); got != want {
			t.Fatalf("remainingPct(%v) = %d, quer %d", in, got, want)
		}
	}
}
