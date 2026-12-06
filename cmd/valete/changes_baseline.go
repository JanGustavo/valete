package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// changesBaseline é o que já estava pendente no git antes da tarefa:
// caminho → status + hash do conteúdo. Esses arquivos não aparecem em
// RESULTADO E MUDANÇAS, a menos que a tarefa os altere de novo (antes o
// painel listava dist/ e outros arquivos soltos que ninguém tocou).
type changesBaseline map[string]string

// snapshotChanges grava o estado pendente atual; sem git ou fora de um
// repositório devolve nil (nada é filtrado).
func snapshotChanges(ctx context.Context, workDir string) changesBaseline {
	out, err := runGit(ctx, workDir, "status", "--short", "--untracked-files=all")
	if err != nil {
		return nil
	}
	base := changesBaseline{}
	for _, raw := range splitStatus(out) {
		path := statusPath(raw)
		base[path] = fingerprint(workDir, raw, path)
	}
	return base
}

// unchanged diz se a linha de status já estava assim antes da tarefa.
func (b changesBaseline) unchanged(workDir, raw string) bool {
	if b == nil {
		return false
	}
	path := statusPath(raw)
	fp, ok := b[path]
	return ok && fp == fingerprint(workDir, raw, path)
}

func splitStatus(out string) []string {
	var lines []string
	for _, raw := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if len(raw) >= 4 {
			lines = append(lines, raw)
		}
	}
	return lines
}

// statusPath tira o código de status e, em renomeações, fica com o destino.
func statusPath(raw string) string {
	path := strings.TrimSpace(raw[3:])
	if i := strings.Index(path, " -> "); i >= 0 {
		path = path[i+4:]
	}
	return strings.Trim(path, `"`)
}

func fingerprint(workDir, raw, path string) string {
	code := raw[:2]
	if !filepath.IsLocal(path) {
		return code
	}
	f, err := os.Open(filepath.Join(workDir, path))
	if err != nil {
		return code + ":-"
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return code + ":?"
	}
	return code + ":" + hex.EncodeToString(h.Sum(nil))
}
