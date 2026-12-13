package cmd

import (
	"github.com/nicksenap/grove/internal/console"
	"github.com/nicksenap/grove/internal/workspace"
	"github.com/spf13/cobra"
)

var resetDiscard bool

var resetCmd = &cobra.Command{
	Use:   "reset [NAME]",
	Short: "Switch workspace repos back to their workspace branch, then sync",
	Long: `Auto-detects the workspace from the current directory if no name is given.
Dirty worktrees are skipped. Use --discard to drop tracked changes when switching
branches. Reset exits non-zero if any repo fails to switch or sync.`,
	Args: cobra.MaximumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		name := ""
		if len(args) > 0 {
			name = args[0]
		}

		ws, err := workspace.ResolveWorkspace(name)
		if err != nil {
			exitError(err.Error())
		}

		result, err := workspace.NewService().Reset(ws.Name, resetDiscard)
		if err == nil || len(result.Failed) > 0 {
			console.Infof("Reset %s: %d ready, %d skipped, %d failed", ws.Name, len(result.Ready), len(result.Skipped), len(result.Failed))
		}
		if err != nil {
			exitError(err.Error())
		}
	},
}

func init() {
	resetCmd.Flags().BoolVar(&resetDiscard, "discard", false, "Discard tracked local changes so a dirty repo can switch")
	resetCmd.ValidArgsFunction = completeWorkspaceNames
}
