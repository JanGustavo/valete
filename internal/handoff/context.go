package handoff

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Escopos suportados para arquivos de contexto em .valete/.
const (
	ContextProject = "project"
	ContextDev     = "dev"
	ContextQA      = "qa"

	contextFileProject = "context.md"
	contextFileDev     = "dev-context.md"
	contextFileQA      = "qa-context.md"
)

// DefaultContextTemplate devolve o modelo inicial de markdown para cada escopo.
// Comentários HTML servem de guia humano e podem ser ignorados quando vazios.
func DefaultContextTemplate(scope string) string {
	switch normalizeScope(scope) {
	case ContextDev:
		return `# Contexto do Dev (♥)

<!-- Convenções de código, arquitetura, bibliotecas permitidas e padrões técnicos específicos para o Dev. -->
`
	case ContextQA:
		return `# Contexto do QA (♠)

<!-- Critérios de aceite, invariantes que reprovam a entrega e cenários de integração obrigatórios para o QA. -->
`
	default:
		return `# Contexto Central do Projeto

<!-- Regras de negócio globais, contratos entre módulos e fluxos críticos compartilhados por Dev e QA. -->
`
	}
}

func normalizeScope(scope string) string {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "", "project", "projeto", "central":
		return ContextProject
	case "dev":
		return ContextDev
	case "qa":
		return ContextQA
	default:
		return ""
	}
}

// ContextPath devolve o caminho do contexto central vivo (.valete/context.md).
func (h *Handoff) ContextPath() string {
	return filepath.Join(h.root, ".valete", contextFileProject)
}

// RoleContextPath devolve o caminho do arquivo de contexto para "project", "dev" ou "qa".
func (h *Handoff) RoleContextPath(scope string) (string, error) {
	switch normalizeScope(scope) {
	case ContextProject:
		return filepath.Join(h.root, ".valete", contextFileProject), nil
	case ContextDev:
		return filepath.Join(h.root, ".valete", contextFileDev), nil
	case ContextQA:
		return filepath.Join(h.root, ".valete", contextFileQA), nil
	default:
		return "", fmt.Errorf("handoff: escopo de contexto inválido %q (use project, dev ou qa)", scope)
	}
}

// ReadContext lê o contexto central vivo (.valete/context.md).
func (h *Handoff) ReadContext(ctx context.Context) (string, error) {
	return h.ReadRoleContext(ctx, ContextProject)
}

// WriteContext grava o contexto central vivo em .valete/context.md.
func (h *Handoff) WriteContext(ctx context.Context, content string) error {
	return h.WriteRoleContext(ctx, ContextProject, content)
}

// ReadRoleContext lê o arquivo de contexto do escopo indicado ("project", "dev" ou "qa").
// Se o arquivo ainda não existir, devolve "" e nil.
func (h *Handoff) ReadRoleContext(ctx context.Context, scope string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("handoff: ler contexto (%s): %w", scope, err)
	}
	path, err := h.RoleContextPath(scope)
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("handoff: ler contexto %s: %w", path, err)
	}
	return string(raw), nil
}

// WriteRoleContext grava o conteúdo do contexto para o escopo indicado.
func (h *Handoff) WriteRoleContext(ctx context.Context, scope, content string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("handoff: escrever contexto (%s): %w", scope, err)
	}
	path, err := h.RoleContextPath(scope)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("handoff: escrever contexto: %w", err)
	}
	if !strings.HasSuffix(content, "\n") && content != "" {
		content += "\n"
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("handoff: escrever contexto %s: %w", path, err)
	}
	return nil
}

// EnsureDefaultContexts cria os arquivos context.md, dev-context.md e qa-context.md
// que ainda não existirem em .valete/, preservando os que já tiverem conteúdo.
func (h *Handoff) EnsureDefaultContexts(ctx context.Context) ([]string, error) {
	var created []string
	for _, scope := range []string{ContextProject, ContextDev, ContextQA} {
		path, err := h.RoleContextPath(scope)
		if err != nil {
			return nil, err
		}
		if _, statErr := os.Stat(path); statErr == nil {
			continue
		} else if !errors.Is(statErr, fs.ErrNotExist) {
			return nil, fmt.Errorf("handoff: verificar %s: %w", path, statErr)
		}
		if err := h.WriteRoleContext(ctx, scope, DefaultContextTemplate(scope)); err != nil {
			return nil, err
		}
		created = append(created, path)
	}
	return created, nil
}
