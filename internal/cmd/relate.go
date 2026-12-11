package cmd

import (
	"fmt"

	"github.com/jrdn/tt/internal/task"
	"github.com/spf13/cobra"
)

func newRelateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "relate <from-id> <type> <to-id>",
		Aliases: []string{"r"},
		Short:   "Add a relation between tasks (blocks, duplicates, related)",
		Long: `Add a relation between tasks.

Each ID can be a plain task ID or a qualified ID (<project>.<task_id> or <project>:<task_id>).
Cross-project relations are not supported on a server — both tasks must be in the same project.`,
		Args: cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			relType := args[1]
			switch relType {
			case "blocks", "duplicates", "related":
			default:
				return fmt.Errorf("unknown relation type %q (use: blocks, duplicates, related)", relType)
			}

			fromQt, err := resolveTask(args[0])
			if err != nil {
				return fmt.Errorf("from: %w", err)
			}
			defer fromQt.Close()

			toQt, err := resolveTask(args[2])
			if err != nil {
				return fmt.Errorf("to: %w", err)
			}
			defer toQt.Close()

			// Cross-project relations are not supported on the server.
			if fromQt.project != toQt.project {
				return fmt.Errorf("cross-project relations are not supported: %s is in %s and %s is in %s; reference the other ticket in the body or a comment", args[0], fromQt.project, args[2], toQt.project)
			}

			from, err := fromQt.store.Get(cmd.Context(), fromQt.id)
			if err != nil {
				return fmt.Errorf("from: %w", err)
			}
			to, err := toQt.store.Get(cmd.Context(), toQt.id)
			if err != nil {
				return fmt.Errorf("to: %w", err)
			}
			if err := fromQt.store.AddRelation(cmd.Context(), fromQt.id, relType, toQt.id); err != nil {
				return err
			}
			if jsonOutput {
				return printJSON(task.Relation{FromID: from.ID, ToID: to.ID, Type: relType})
			}
			fmt.Printf("%s %s %s\n", args[0], relType, args[2])
			return nil
		},
	}
	cmd.SilenceUsage = true
	return cmd
}
