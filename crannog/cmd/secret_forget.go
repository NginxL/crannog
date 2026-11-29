package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
	"github.com/hettiger/crannog/internal/secret"
)

var secretForgetCmd = &cobra.Command{
	Use:   "forget <name> [branch]",
	Short: "Forget a secret",
	Long: `Forgets a secret, by default everywhere here (--all, -a): globally, in
the current repository and in the crannog of a branch, by default the
checked-out one. --global (-g), --repository (-r) and --crannog (-c)
forget it on one level only. Other repositories and crannogs keep theirs.

The running proxies that used it get the less specific level instead, if
there is one.`,
	Example: `  crannog secret forget github-token
  crannog secret forget github-token -r
  crannog secret forget github-token -c feature/x`,
	Args:              secretArgs,
	ValidArgsFunction: completeSecretArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		m, err := crannog.NewOutsideRepository(newUI(false))
		if err != nil {
			return err
		}
		var kinds []secret.Kind
		if secretGlobal || secretRepository || secretCrannog {
			kinds = []secret.Kind{secretKind()}
		}
		return m.ForgetSecret(args[0], kinds, secondArg(args))
	},
}

func init() {
	addSecretLevelFlags(secretForgetCmd)
	secretForgetCmd.Flags().BoolVarP(&secretAll, "all", "a", false, "globally, in the current repository and in the crannog of a branch (the default)")
	secretForgetCmd.MarkFlagsMutuallyExclusive("global", "repository", "crannog", "all")
	secretCmd.AddCommand(secretForgetCmd)
}
