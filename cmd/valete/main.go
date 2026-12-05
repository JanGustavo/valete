// Command valete orquestra agentes de IA dev e QA por troca de tarefas.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func main() {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "valete: obter diretório atual: %v\n", err)
		os.Exit(1)
	}
	if err := newRootCmd(dir).Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "valete: %v\n", err)
		os.Exit(1)
	}
}

func newRootCmd(dir string) *cobra.Command {
	root := &cobra.Command{
		Use:           "valete",
		Short:         "Orquestra agentes dev e QA por troca de tarefas",
		Version:       versionLine(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newRunCmd(dir), newStatusCmd(dir), newVersionCmd())
	return root
}
