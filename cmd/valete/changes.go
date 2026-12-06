package main

import (
	"bytes"
	"context"
	"fmt"
	"github.com/jangustavo/valete/internal/notify"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/jangustavo/valete/internal/orchestrator"
)

const (
	maxDiffLines        = 80
	maxNewFileLines     = 20
	maxNewFileBytes     = 64 << 10
	maxUntrackedPreview = 4
)

type gitChangesReader struct {
	workDir  string
	baseline changesBaseline // pendências de antes da tarefa, ocultadas
}

// Mensagens para quando não dá para mostrar diff: não são erros da tarefa,
// então viram texto explicativo em vez de "aviso: exit status 128".
const (
	noRepoNotice = "Esta pasta não é um repositório git, então não há diff para mostrar.\n" +
		"O que o Dev entregou e o parecer do QA estão em .valete/tasks/<id>/ (brief.md e report.md).\n" +
		"Para ver as mudanças aqui nas próximas tarefas: git init"
	noGitNotice = "git não encontrado: instale o git para ver aqui os arquivos alterados.\n" +
		"O que o Dev entregou e o parecer do QA estão em .valete/tasks/<id>/ (brief.md e report.md)."
)

func (r gitChangesReader) ReadChanges(ctx context.Context) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return noGitNotice, nil
	}
	if _, err := runGit(ctx, r.workDir, "rev-parse", "--is-inside-work-tree"); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("consultar git: %w", ctx.Err())
		}
		return noRepoNotice, nil
	}
	statusOut, err := runGit(ctx, r.workDir, "status", "--short", "--untracked-files=all")
	if err != nil {
		return "", fmt.Errorf("consultar git status: %w", err)
	}

	var statusLines, untracked, tracked []string
	hidden := 0
	for _, raw := range splitStatus(statusOut) {
		path := statusPath(raw)
		if isValeteInternalPath(path) {
			continue
		}
		if r.baseline.unchanged(r.workDir, raw) {
			hidden++
			continue
		}
		statusLines = append(statusLines, raw)
		if strings.HasPrefix(raw, "?? ") {
			untracked = append(untracked, path)
		} else {
			tracked = append(tracked, path)
		}
	}

	var diffOut string
	if r.baseline == nil {
		diffOut, _ = runGit(ctx, r.workDir, "diff", "--no-color", "-U2", "--", ".", ":(exclude).valete")
	} else if len(tracked) > 0 {
		diffOut, _ = runGit(ctx, r.workDir, append([]string{"diff", "--no-color", "-U2", "--"}, tracked...)...)
	}

	var b strings.Builder
	note := ""
	if hidden > 0 {
		note = fmt.Sprintf("\n\n(%d arquivo(s) já pendente(s) antes da tarefa e não alterado(s) foram omitidos)", hidden)
	}
	if len(statusLines) == 0 && strings.TrimSpace(diffOut) == "" {
		if hidden > 0 {
			return "A tarefa não alterou arquivos do projeto." + note, nil
		}
		return "Nenhuma alteração pendente fora de .valete/.", nil
	}
	if len(statusLines) > 0 {
		b.WriteString("== Arquivos ==\n")
		b.WriteString(strings.Join(statusLines, "\n"))
	}
	if trimmedDiff := strings.TrimSpace(diffOut); trimmedDiff != "" {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("== Diff ==\n")
		b.WriteString(capLines(trimmedDiff, maxDiffLines))
	}
	if len(untracked) > 0 {
		previewed := 0
		for _, rel := range untracked {
			if previewed >= maxUntrackedPreview {
				b.WriteString(fmt.Sprintf("\n... +%d arquivo(s) novo(s)", len(untracked)-previewed))
				break
			}
			preview := readNewFilePreview(r.workDir, rel)
			if preview == "" {
				continue
			}
			if b.Len() > 0 {
				b.WriteString("\n\n")
			}
			b.WriteString(preview)
			previewed++
		}
	}
	return b.String() + note, nil
}

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg != "" {
			return "", fmt.Errorf("%w: %s", err, msg)
		}
		return "", err
	}
	return out.String(), nil
}

func isValeteInternalPath(p string) bool {
	p = strings.Trim(p, `"`)
	return p == ".valete" || strings.HasPrefix(p, ".valete/")
}

func readNewFilePreview(workDir, rel string) string {
	if !filepath.IsLocal(rel) {
		return ""
	}
	full := filepath.Join(workDir, rel)
	info, err := os.Stat(full)
	if err != nil || info.IsDir() || info.Size() > maxNewFileBytes {
		return ""
	}
	data, err := os.ReadFile(full)
	if err != nil || bytes.IndexByte(data, 0) >= 0 {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	var b strings.Builder
	b.WriteString(fmt.Sprintf("+++ b/%s (novo)\n", rel))
	limit := min(len(lines), maxNewFileLines)
	for i := 0; i < limit; i++ {
		b.WriteString("+ " + lines[i])
		if i+1 < limit {
			b.WriteByte('\n')
		}
	}
	if len(lines) > maxNewFileLines {
		b.WriteString(fmt.Sprintf("\n... (+%d linhas)", len(lines)-maxNewFileLines))
	}
	return b.String()
}

func capLines(text string, limit int) string {
	lines := strings.Split(text, "\n")
	if len(lines) <= limit {
		return text
	}
	return strings.Join(lines[:limit], "\n") + fmt.Sprintf("\n... (+%d linhas; rode `git diff` para ver tudo)", len(lines)-limit)
}

type tuiTaskStarter struct {
	o      *orchestrator.Orchestrator
	notify notify.Notifier
	mu     sync.Mutex
	events []<-chan orchestrator.Event
}

func (s *tuiTaskStarter) Start(ctx context.Context, goal string) (<-chan orchestrator.Event, error) {
	ch, err := s.o.Run(ctx, goal)
	if err != nil {
		return nil, err
	}
	ch = notify.Watch(ctx, ch, s.notify, notify.Task{Goal: goal})
	s.mu.Lock()
	s.events = append(s.events, ch)
	s.mu.Unlock()
	return ch, nil
}

func (s *tuiTaskStarter) drainAll(initial <-chan orchestrator.Event) {
	if initial != nil {
		for range initial {
		}
	}
	s.mu.Lock()
	list := append([]<-chan orchestrator.Event(nil), s.events...)
	s.mu.Unlock()
	for _, ch := range list {
		for range ch {
		}
	}
}
