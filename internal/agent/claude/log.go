package claude

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// maxLogBytes limita o tamanho por arquivo de log (5 MiB).
	maxLogBytes = 5 << 20
	// maxLogFiles mantém no máximo os 100 logs mais recentes por diretório.
	maxLogFiles = 100
)

// turnLog grava um turno do claude em disco: args executados, linhas NDJSON
// recebidas e stderr. Nunca registra ambiente nem credenciais.
type turnLog struct {
	file      *os.File
	written   int
	truncated bool
}

// redactedFlags são flags cujo valor nunca deve aparecer no log.
var redactedFlags = map[string]bool{
	"--api-key":  true,
	"--password": true,
	"--secret":   true,
	"--token":    true,
}

// nextTurn incrementa o contador de turnos do agente.
func (a *Agent) nextTurn() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.turn++
	return a.turn
}

// openTurnLog cria o arquivo do turno quando LogDir está configurado.
func (a *Agent) openTurnLog(turn int, workDir string, args []string) (*turnLog, error) {
	if a.logDir == "" {
		return nil, nil
	}

	dir := a.logDir
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(workDir, dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("claude: criar diretório de log %s: %w", dir, err)
	}

	name := fmt.Sprintf("%s-%s-%03d.log", logRole(a.role),
		time.Now().UTC().Format("20060102T150405.000000000"), turn)
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("claude: abrir log %s: %w", name, err)
	}
	pruneOldLogs(dir, maxLogFiles)

	l := &turnLog{file: f}
	l.writef("== args ==\n%s\n\n== eventos ==\n", formatArgs(args))
	return l, nil
}

func pruneOldLogs(dir string, keep int) {
	if keep <= 0 {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type item struct {
		path string
		mod  time.Time
		name string
	}
	var logs []item
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".log") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		logs = append(logs, item{
			path: filepath.Join(dir, entry.Name()),
			mod:  info.ModTime(),
			name: entry.Name(),
		})
	}
	if len(logs) <= keep {
		return
	}
	sort.Slice(logs, func(i, j int) bool {
		if logs[i].mod.Equal(logs[j].mod) {
			return logs[i].name > logs[j].name
		}
		return logs[i].mod.After(logs[j].mod)
	})
	for _, old := range logs[keep:] {
		_ = os.Remove(old.path)
	}
}

func logRole(role string) string {
	role = strings.TrimSpace(role)
	if role == "" {
		return "claude"
	}
	role = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		default:
			return '-'
		}
	}, role)
	return role
}

// formatArgs junta os args, mascarando valores de flags sensíveis
// tanto na forma "--flag valor" quanto "--flag=valor".
func formatArgs(args []string) string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if redactedFlags[arg] && i+1 < len(args) {
			out = append(out, arg, "<redacted>")
			i++
			continue
		}
		if flag, _, ok := strings.Cut(arg, "="); ok && redactedFlags[flag] {
			out = append(out, flag+"=<redacted>")
			continue
		}
		out = append(out, arg)
	}
	return strings.Join(out, " ")
}

func (l *turnLog) writeRaw(p []byte) {
	if l == nil || l.truncated {
		return
	}
	if l.written+len(p) > maxLogBytes {
		l.truncated = true
		_, _ = fmt.Fprintf(l.file, "\n== log truncado em %d bytes ==\n", maxLogBytes)
		return
	}
	n, _ := l.file.Write(p)
	l.written += n
}

func (l *turnLog) writef(format string, values ...any) {
	if l == nil {
		return
	}
	l.writeRaw([]byte(fmt.Sprintf(format, values...)))
}

// line registra uma linha NDJSON exatamente como chegou.
func (l *turnLog) line(raw []byte) {
	if l == nil {
		return
	}
	buf := make([]byte, len(raw)+1)
	copy(buf, raw)
	buf[len(raw)] = '\n'
	l.writeRaw(buf)
}

// finish registra stderr e o exit code ao fim do turno.
func (l *turnLog) finish(exitCode int, stderr string) {
	if l == nil {
		return
	}
	l.writef("\n== stderr (exit %d) ==\n", exitCode)
	if text := strings.TrimSpace(stderr); text != "" {
		l.writef("%s\n", text)
	}
}

func (l *turnLog) close() {
	if l == nil {
		return
	}
	_ = l.file.Close()
}
