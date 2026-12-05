package main

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/jangustavo/valete/internal/guide"
)

func newFirstUseCmd() *cobra.Command {
	var (
		raw     bool
		noPager bool
	)

	cmd := &cobra.Command{
		Use:     "first-use",
		Aliases: []string{"first_use", "quickstart", "guia"},
		Short:   "Abre o guia visual de primeiro uso do Valete",
		Long:    "Exibe um guia interativo passo a passo explicando o fluxo Dev ↔ QA, comandos iniciais, permissões e .valete/config.json.",
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			md := guide.Raw()
			if raw {
				_, err := fmt.Fprint(out, md)
				return err
			}
			if !noPager && isTerminalWriter(out) {
				return guide.RunPager(cmd.Context(), md)
			}
			_, err := fmt.Fprintln(out, guide.Render(md, 88))
			return err
		},
	}

	cmd.Flags().BoolVar(&raw, "raw", false, "imprime o Markdown bruto")
	cmd.Flags().BoolVar(&noPager, "no-pager", false, "imprime o guia renderizado direto no stdout sem abrir pager")
	return cmd
}

func isTerminalWriter(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}
