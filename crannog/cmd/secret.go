package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/hettiger/crannog/internal/crannog"
	"github.com/hettiger/crannog/internal/secret"
)

// maxSecretInput bounds what crannog secret set reads from a pipe.
const maxSecretInput = 1 << 20

var (
	secretGlobal     bool
	secretRepository bool
	secretCrannog    bool
	secretAll        bool
)

var secretCmd = &cobra.Command{
	Use:   "secret",
	Short: "Set, forget and list the secrets the proxy adds to requests",
	Long: `Manages the secrets the proxy of a crannog adds to requests, e.g. a token
for an API: the agent only sees a placeholder. A secret is set globally, for
a repository or for a crannog; a crannog uses the most specific one. Its
setup's iron-proxy.yaml names it by its name, as
/etc/iron-proxy/secrets/<name>.

crannog keeps secrets in its own keychain, ~/.crannog/secrets.keychain-db,
and gives each running proxy its secrets in memory, never on disk.`,
}

var secretSetCmd = &cobra.Command{
	Use:   "set <name> [branch]",
	Short: "Set a secret",
	Long: `Sets a secret, by default globally: --repository (-r) sets it for the
current repository, --crannog (-c) for the crannog of a branch, by default
the checked-out one.

crannog asks for the value without showing it. From a pipe, it reads the
value from stdin, without one trailing newline. The running proxies that
use the secret get the new value.`,
	Example: `  crannog secret set github-token
  crannog secret set stripe-key -r
  crannog secret set github-token -c feature/x
  op read op://Private/GitHub/token | crannog secret set github-token`,
	Args:              secretArgs,
	ValidArgsFunction: completeSecretArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		m, err := crannog.NewOutsideRepository(newUI(false))
		if err != nil {
			return err
		}
		return m.SetSecret(args[0], secretKind(), secondArg(args), readSecretValue(args[0]))
	},
}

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

var secretListCmd = &cobra.Command{
	Use:   "list [name]",
	Short: "List the secrets, never their values",
	Long: `Lists the secrets that apply here: global ones, those of the current
repository and those of the crannog of the checked-out branch, or with
--crannog (-c) of the crannog of a branch. For each, it shows the level the
crannog uses and the levels that level hides.

With a name, it lists where that secret is set, in all repositories and
crannogs, also those that no longer exist.`,
	Example: `  crannog secret list
  crannog secret list -c feature/x
  crannog secret list github-token`,
	Args: cobra.MaximumNArgs(1),
	ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if secretCrannog {
			return completeFirstArg(startBranches)(cmd, args, toComplete)
		}
		return completeFirstArg(secretNames)(cmd, args, toComplete)
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		m, err := crannog.NewOutsideRepository(newUI(false))
		if err != nil {
			return err
		}
		if len(args) == 1 && !secretCrannog {
			return listSecretPlaces(cmd, m, args[0])
		}
		uses, orphaned, err := m.Secrets(firstArg(args), secretCrannog)
		if err != nil {
			return err
		}
		if len(uses) == 0 {
			fmt.Fprintln(cmd.ErrOrStderr(), "No secrets apply here. Set one with crannog secret set.")
		} else {
			t := newTable("NAME", "USED", "ALSO SET")
			for _, u := range uses {
				also := make([]string, 0, len(u.Also))
				for _, k := range u.Also {
					also = append(also, k.String())
				}
				t.Row(u.Name, u.Used.String(), strings.Join(also, ", "))
			}
			if _, err := lipgloss.Fprintln(cmd.OutOrStdout(), t); err != nil {
				return err
			}
		}
		if len(orphaned) > 0 {
			fmt.Fprintf(cmd.ErrOrStderr(), "Also kept for repositories or crannogs that no longer exist: %s; crannog secret list <name> shows where.\n",
				strings.Join(orphaned, ", "))
		}
		return nil
	},
}

func listSecretPlaces(cmd *cobra.Command, m *crannog.Manager, name string) error {
	places, err := m.SecretPlaces(name)
	if err != nil {
		return err
	}
	t := newTable("WHERE", "LEVEL")
	for _, p := range places {
		level := p.Kind.String()
		if p.Missing {
			level += " (not found)"
		}
		where := p.Where
		if where == "" {
			where = "everywhere"
		}
		t.Row(where, level)
	}
	_, err = lipgloss.Fprintln(cmd.OutOrStdout(), t)
	return err
}

// secretArgs checks the arguments of set and forget: a name, and a
// branch only for --crannog or, for forget, --all, its default.
func secretArgs(cmd *cobra.Command, args []string) error {
	if err := cobra.RangeArgs(1, 2)(cmd, args); err != nil {
		return err
	}
	if len(args) == 2 && !takesBranch(cmd) {
		if cmd.Name() == "forget" {
			return errors.New("a branch needs --all (-a) or --crannog (-c)")
		}
		return errors.New("a branch needs --crannog (-c)")
	}
	return nil
}

// takesBranch reports whether the level of set or forget takes a branch:
// --crannog, and for forget --all, also when it is not given.
func takesBranch(cmd *cobra.Command) bool {
	if cmd.Name() == "forget" {
		return !secretGlobal && !secretRepository
	}
	return secretCrannog
}

// completeSecretArgs completes the name, then the branch of --crannog or
// --all.
func completeSecretArgs(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	if len(args) == 0 {
		return completeFirstArg(secretNames)(cmd, args, toComplete)
	}
	if len(args) == 1 && takesBranch(cmd) {
		return completeFirstArg(startBranches)(cmd, nil, toComplete)
	}
	return nil, cobra.ShellCompDirectiveNoFileComp
}

// secretNames lists the names of all secrets, for shell completion. It
// unlocks crannog's keychain, the one side effect completion may have
// (ADR 0027).
func secretNames() ([]string, error) {
	m, err := crannog.NewOutsideRepository(newUI(false))
	if err != nil {
		return nil, err
	}
	return m.SecretNames()
}

// secretKind returns the level of --global, --repository or --crannog;
// global without one.
func secretKind() secret.Kind {
	switch {
	case secretRepository:
		return secret.Repository
	case secretCrannog:
		return secret.Crannog
	default:
		return secret.Global
	}
}

func secondArg(args []string) string {
	if len(args) > 1 {
		return args[1]
	}
	return ""
}

// readSecretValue returns how crannog secret set reads the value: hidden
// from the terminal, or from stdin without one trailing newline.
func readSecretValue(name string) func() (string, error) {
	return func() (string, error) {
		fd := int(os.Stdin.Fd())
		if term.IsTerminal(fd) {
			fmt.Fprintf(os.Stderr, "Value of %s: ", name)
			b, err := term.ReadPassword(fd)
			fmt.Fprintln(os.Stderr)
			if errors.Is(err, io.EOF) {
				// Ctrl-D on an empty line: no value.
				return "", nil
			}
			return string(b), err
		}
		b, err := io.ReadAll(io.LimitReader(os.Stdin, maxSecretInput+1))
		if err != nil {
			return "", err
		}
		if len(b) > maxSecretInput {
			return "", errors.New("the value on stdin is too large")
		}
		return trimNewline(string(b)), nil
	}
}

// trimNewline removes one trailing newline, \n or \r\n.
func trimNewline(s string) string {
	if t, ok := strings.CutSuffix(s, "\n"); ok {
		return strings.TrimSuffix(t, "\r")
	}
	return s
}

func init() {
	for _, c := range []*cobra.Command{secretSetCmd, secretForgetCmd} {
		c.Flags().BoolVarP(&secretGlobal, "global", "g", false, "the global level")
		c.Flags().BoolVarP(&secretRepository, "repository", "r", false, "the level of the current repository")
		c.Flags().BoolVarP(&secretCrannog, "crannog", "c", false, "the level of the crannog of a branch, by default the checked-out one")
	}
	secretForgetCmd.Flags().BoolVarP(&secretAll, "all", "a", false, "globally, in the current repository and in the crannog of a branch (the default)")
	secretSetCmd.MarkFlagsMutuallyExclusive("global", "repository", "crannog")
	secretForgetCmd.MarkFlagsMutuallyExclusive("global", "repository", "crannog", "all")
	secretListCmd.Flags().BoolVarP(&secretCrannog, "crannog", "c", false, "the crannog of a branch instead of the checked-out one")
	secretCmd.AddCommand(secretSetCmd, secretForgetCmd, secretListCmd)
	rootCmd.AddCommand(secretCmd)
}
