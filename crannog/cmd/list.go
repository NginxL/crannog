package cmd

import (
	"strconv"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
	"github.com/hettiger/crannog/internal/ui"
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List the repository's crannogs",
	Long: `Lists the crannogs of the current repository: start branch, status,
running sessions and the host name to reach the crannog with SSH.`,
	Args:              cobra.NoArgs,
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		m, err := crannog.New(newUI(false))
		if err != nil {
			return err
		}
		list, err := m.List()
		if err != nil {
			return err
		}
		if len(list) == 0 {
			messages(cmd).Info("No crannogs in this repository. Start one with %s", ui.Command("crannog checkout"))
			return nil
		}
		t := ui.NewTable("BRANCH", "STATUS", "SESSIONS", "SSH HOST")
		for _, c := range list {
			sessions := ui.None()
			if c.Sessions > 0 {
				sessions = strconv.Itoa(c.Sessions)
			}
			t.Row(ui.Branch(c.Branch), ui.Status(c.Status), sessions, ui.Dim(c.SSHHost))
		}
		_, err = lipgloss.Fprintln(cmd.OutOrStdout(), t)
		return err
	},
}

func init() {
	rootCmd.AddCommand(listCmd)
}
