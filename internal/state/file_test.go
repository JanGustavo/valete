package state

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"
)

func sampleTasks() []Task {
	at := time.Date(2026, 12, 5, 10, 30, 0, 123456789, time.UTC)
	return []Task{
		{
			ID:         "t1",
			Goal:       "criar parser",
			Status:     StatusRunning,
			Attempts:   1,
			DevSession: "dev-1",
			QASession:  "qa-1",
			WorkDir:    "/tmp/proj",
			DevAgent:   "agy",
			QAAgent:    "agy",
			DevModel:   "gemini-4-hydrogen-low",
			QAModel:    "claude-sonnet-5-5-low",
			LastError:  "falha anterior",
			UpdatedAt:  at,
		},
		{
			ID:        "t2",
			Goal:      "ajustar testes",
			Status:    StatusIdle,
			Attempts:  0,
			UpdatedAt: at.Add(time.Hour),
		},
	}
}

func TestFileStoreRoundTrip(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	tasks := sampleTasks()

	s := NewFileStore(root)
	for _, task := range tasks {
		if err := s.Save(ctx, task); err != nil {
			t.Fatalf("Save(%s): %v", task.ID, err)
		}
	}

	got, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if !reflect.DeepEqual(got, tasks) {
		t.Fatalf("List = %#v, quer %#v", got, tasks)
	}

	// Reabrir outra instância comprova a persistência em disco.
	s2 := NewFileStore(root)
	task, err := s2.Get(ctx, "t1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !reflect.DeepEqual(task, tasks[0]) {
		t.Fatalf("Get = %#v, quer %#v", task, tasks[0])
	}

	wantPath := filepath.Join(root, ".valete", "state.json")
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("arquivo de estado ausente em %s: %v", wantPath, err)
	}
}

func TestFileStoreSaveReplaces(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	s := NewFileStore(root)

	task := sampleTasks()[0]
	if err := s.Save(ctx, task); err != nil {
		t.Fatalf("Save inicial: %v", err)
	}

	task.Status = StatusCompleted
	task.Attempts = 2
	if err := s.Save(ctx, task); err != nil {
		t.Fatalf("Save atualizado: %v", err)
	}

	tasks, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("tarefas = %d, quer 1", len(tasks))
	}
	if tasks[0].Status != StatusCompleted || tasks[0].Attempts != 2 {
		t.Fatalf("tarefa = %#v", tasks[0])
	}
}

func TestFileStoreMissingFile(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	s := NewFileStore(root)

	tasks, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List em estado vazio: %v", err)
	}
	if len(tasks) != 0 {
		t.Fatalf("tarefas = %d, quer 0", len(tasks))
	}

	if _, err := s.Get(ctx, "nao-existe"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get ausente: err = %v, quer ErrNotFound", err)
	}
}

func TestFileStoreCorruptFile(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	path := filepath.Join(root, ".valete", "state.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, []byte("{nao é json"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	s := NewFileStore(root)
	if _, err := s.List(ctx); err == nil {
		t.Fatal("List com arquivo corrompido: erro esperado")
	}
}

func TestFileStoreAtomicWrite(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	s := NewFileStore(root)

	if err := s.Save(ctx, sampleTasks()[0]); err != nil {
		t.Fatalf("Save: %v", err)
	}

	entries, err := os.ReadDir(filepath.Join(root, ".valete"))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	var hasState bool
	for _, e := range entries {
		if e.Name() == "state.json" {
			hasState = true
		} else if e.Name() != "state.json.lock" {
			t.Fatalf("entrada inesperada (possível temporário): %s", e.Name())
		}
	}
	if !hasState {
		t.Fatalf("state.json ausente em %v", entries)
	}
}

func TestFileStoreSaveEmptyID(t *testing.T) {
	s := NewFileStore(t.TempDir())
	if err := s.Save(context.Background(), Task{Goal: "sem id"}); err == nil {
		t.Fatal("Save com ID vazio: erro esperado")
	}
}

func TestFileStoreCanceledContext(t *testing.T) {
	root := t.TempDir()
	s := NewFileStore(root)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := s.Save(ctx, sampleTasks()[0]); !errors.Is(err, context.Canceled) {
		t.Fatalf("Save com ctx cancelado: err = %v, quer context.Canceled", err)
	}
	if _, err := s.List(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("List com ctx cancelado: err = %v, quer context.Canceled", err)
	}
	if _, err := s.Get(ctx, "t1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Get com ctx cancelado: err = %v, quer context.Canceled", err)
	}
}

func TestFileStoreConcurrentSaves(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	s := NewFileStore(root)

	const n = 20
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := string(rune('a' + i))
			if err := s.Save(ctx, Task{ID: id, Goal: "concorrente"}); err != nil {
				t.Errorf("Save(%s): %v", id, err)
			}
		}(i)
	}
	wg.Wait()

	tasks, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(tasks) != n {
		t.Fatalf("tarefas = %d, quer %d", len(tasks), n)
	}
}

func TestFileStoreConcurrentSeparateInstances(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()

	const n = 12
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			// Instâncias distintas simulam múltiplos processos/locks no mesmo dir.
			store := NewFileStore(root)
			id := string(rune('a' + i))
			if err := store.Save(ctx, Task{ID: id, Goal: "concorrente"}); err != nil {
				t.Errorf("Save(%s): %v", id, err)
			}
		}(i)
	}
	wg.Wait()

	tasks, err := NewFileStore(root).List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(tasks) != n {
		t.Fatalf("tarefas = %d, quer %d (perda por concorrência)", len(tasks), n)
	}
}

func TestProjectQASessionPerAgentAndReset(t *testing.T) {
	ctx := context.Background()
	s := NewFileStore(t.TempDir())

	if got, err := s.GetProjectQASession(ctx, "agy"); err != nil || got != "" {
		t.Fatalf("sessão inicial = (%q, %v), quer vazio", got, err)
	}
	if err := s.SaveProjectQASession(ctx, "agy", "conv-agy-1"); err != nil {
		t.Fatalf("SaveProjectQASession agy: %v", err)
	}
	if err := s.SaveProjectQASession(ctx, "fake", "conv-fake-1"); err != nil {
		t.Fatalf("SaveProjectQASession fake: %v", err)
	}
	if got, _ := s.GetProjectQASession(ctx, "agy"); got != "conv-agy-1" {
		t.Fatalf("agy session = %q, quer conv-agy-1", got)
	}
	if got, _ := s.GetProjectQASession(ctx, "fake"); got != "conv-fake-1" {
		t.Fatalf("fake session = %q, quer conv-fake-1", got)
	}

	// Salvar tarefa junto não apaga ProjectQASessions.
	if err := s.Save(ctx, Task{ID: "t1", Goal: "g1", Status: StatusCompleted}); err != nil {
		t.Fatalf("Save task: %v", err)
	}
	if got, _ := s.GetProjectQASession(ctx, "agy"); got != "conv-agy-1" {
		t.Fatalf("agy session após Save task = %q, quer conv-agy-1", got)
	}

	// Limpar agy mantém fake intacta.
	if err := s.SaveProjectQASession(ctx, "agy", ""); err != nil {
		t.Fatalf("clear agy: %v", err)
	}
	if got, _ := s.GetProjectQASession(ctx, "agy"); got != "" {
		t.Fatalf("agy session após limpar = %q, quer vazio", got)
	}
	if got, _ := s.GetProjectQASession(ctx, "fake"); got != "conv-fake-1" {
		t.Fatalf("fake session afetada ao limpar agy = %q", got)
	}
}
