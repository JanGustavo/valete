package agy

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// turnLog grava um turno do agy em disco: args executados, linhas NDJSON
// recebidas e stderr. Nunca registra ambiente nem credenciais.
type turnLog struct {
	file *os.File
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
		return nil, fmt.Errorf("agy: criar diretório de log %s: %w", dir, err)
	}

	name := fmt.Sprintf("%s-%s-%03d.log", logRole(a.role),
		time.Now().UTC().Format("20060102T150405.000000000"), turn)
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("agy: abrir log %s: %w", name, err)
	}

	l := &turnLog{file: f}
	l.writef("== args ==\n%s\n\n== eventos ==\n", formatArgs(args))
	return l, nil
}

func logRole(role string) string {
	role = strings.TrimSpace(role)
	if role == "" {
		return "agy"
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

// formatArgs junta os args, mascarando valores de flags sensíveis.
func formatArgs(args []string) string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if redactedFlags[arg] && i+1 < len(args) {
			out = append(out, arg, "<redacted>")
			i++
			continue
		}
		out = append(out, arg)
	}
	return strings.Join(out, " ")
}

func (l *turnLog) writef(format string, values ...any) {
	if l == nil {
		return
	}
	_, _ = fmt.Fprintf(l.file, format, values...)
}

// line registra uma linha NDJSON exatamente como chegou.
func (l *turnLog) line(raw []byte) {
	if l == nil {
		return
	}
	buf := make([]byte, len(raw)+1)
	copy(buf, raw)
	buf[len(raw)] = '\n'
	_, _ = l.file.Write(buf)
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
