package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
)

type logEntry struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	Role    string    `json:"role"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
}

func newLogsCmd(dir string) *cobra.Command {
	var (
		workDir string
		logDir  string
		role    string
		last    bool
		tail    int
		asJSON  bool
	)

	cmd := &cobra.Command{
		Use:               "logs [arquivo]",
		Short:             "Lista ou exibe logs de turno em .valete/logs",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeLogFiles(dir),
		RunE: func(cmd *cobra.Command, args []string) error {
			if workDir == "" {
				workDir = dir
			}
			if logDir == "" {
				logDir = filepath.Join(workDir, ".valete", "logs")
			}

			entries, err := listLogEntries(logDir, role)
			if err != nil {
				return fmt.Errorf("logs: %w", err)
			}

			out := cmd.OutOrStdout()
			if len(args) == 1 {
				target, err := resolveLogArg(logDir, args[0])
				if err != nil {
					return withExitCode(exitUsage, fmt.Errorf("logs: %w", err))
				}
				return printLogFile(out, target, tail)
			}
			if last {
				if len(entries) == 0 {
					return fmt.Errorf("logs: nenhum arquivo encontrado em %s", logDir)
				}
				return printLogFile(out, entries[0].Path, tail)
			}

			if asJSON {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(entries)
			}
			if len(entries) == 0 {
				fmt.Fprintln(out, "nenhum log registrado")
				return nil
			}
			w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "ARQUIVO\tPAPEL\tBYTES\tMODIFICADO")
			for _, e := range entries {
				fmt.Fprintf(w, "%s\t%s\t%d\t%s\n", e.Name, e.Role, e.Size, e.ModTime.UTC().Format(time.RFC3339))
			}
			return w.Flush()
		},
	}

	cmd.Flags().StringVar(&workDir, "workdir", "", "diretório de trabalho (padrão: diretório atual)")
	cmd.Flags().StringVar(&logDir, "log-dir", "", "diretório dos logs (padrão: <workdir>/.valete/logs)")
	cmd.Flags().StringVar(&role, "role", "", "filtra por papel (dev|qa)")
	cmd.Flags().BoolVar(&last, "last", false, "exibe o conteúdo do log mais recente")
	cmd.Flags().IntVar(&tail, "tail", 0, "exibe apenas as últimas N linhas ao mostrar um log")
	cmd.Flags().BoolVar(&asJSON, "json", false, "saída em JSON")
	_ = cmd.RegisterFlagCompletionFunc("role", func(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return filterCompletionPrefix([]string{"dev", "qa"}, toComplete), cobra.ShellCompDirectiveNoFileComp
	})
	return cmd
}

func listLogEntries(logDir, roleFilter string) ([]logEntry, error) {
	items, err := os.ReadDir(logDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var entries []logEntry
	for _, item := range items {
		if item.IsDir() || !strings.HasSuffix(item.Name(), ".log") {
			continue
		}
		role, _, _ := strings.Cut(item.Name(), "-")
		if roleFilter != "" && !strings.EqualFold(role, roleFilter) {
			continue
		}
		info, err := item.Info()
		if err != nil {
			continue
		}
		entries = append(entries, logEntry{
			Name:    item.Name(),
			Path:    filepath.Join(logDir, item.Name()),
			Role:    role,
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].ModTime.Equal(entries[j].ModTime) {
			return entries[i].Name > entries[j].Name
		}
		return entries[i].ModTime.After(entries[j].ModTime)
	})
	return entries, nil
}

func resolveLogArg(logDir, name string) (string, error) {
	if name == "" || name != filepath.Base(name) || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("nome de arquivo inválido %q", name)
	}
	return filepath.Join(logDir, name), nil
}

func printLogFile(out interface{ Write([]byte) (int, error) }, path string, tail int) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("logs: ler %s: %w", path, err)
	}
	text := string(raw)
	if tail > 0 {
		lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
		if len(lines) > tail {
			lines = lines[len(lines)-tail:]
		}
		text = strings.Join(lines, "\n") + "\n"
	}
	_, err = fmt.Fprint(out, text)
	return err
}
