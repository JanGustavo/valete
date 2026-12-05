package main

import (
	"encoding/json"
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/jangustavo/valete/internal/state"
)

func newStatusCmd(dir string) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Lista as tarefas e seus estados",
		RunE: func(cmd *cobra.Command, args []string) error {
			tasks, err := state.NewFileStore(dir).List(cmd.Context())
			if err != nil {
				return fmt.Errorf("status: %w", err)
			}

			out := cmd.OutOrStdout()
			if asJSON {
				if tasks == nil {
					tasks = []state.Task{}
				}
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(tasks)
			}
			if len(tasks) == 0 {
				fmt.Fprintln(out, "nenhuma tarefa registrada")
				return nil
			}

			w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "ID\tSTATUS\tTENTATIVAS\tOBJETIVO")
			for _, task := range tasks {
				fmt.Fprintf(w, "%s\t%s\t%d\t%s\n", task.ID, task.Status, task.Attempts, task.Goal)
			}
			return w.Flush()
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "saída em JSON")
	return cmd
}
