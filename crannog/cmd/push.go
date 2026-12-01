package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
)

var pushCmd = &cobra.Command{
	Use:   "push [branch]",
	Short: "Fast-forward a branch to its crannog and push it",
	Long: `Does what crannog merge does, then pushes the branch where git push
would push it, never with force: to its push remote (branch.<branch>.pushRemote
or remote.pushDefault, as in a fork) under the same name, else to its
upstream (git branch --set-upstream-to). Without either nothing changes.

It pushes with your git configuration and credentials, but in crannog's
sandbox, which lets git and ssh read them, not store new ones: a host key
ssh has not seen or credentials you type are not remembered. Push once
with git itself to store them.`,
	Example: `  crannog push
  crannog push feature/x`,
	Args:              cobra.MaximumNArgs(1),
	ValidArgsFunction: completeFirstArg(startBranches),
	RunE: func(cmd *cobra.Command, args []string) error {
		m, err := crannog.New(newUI(false))
		if err != nil {
			return err
		}
		return m.Push(firstArg(args))
	},
}

func init() {
	rootCmd.AddCommand(pushCmd)
}
