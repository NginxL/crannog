package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hettiger/crannog/internal/crannog"
	"github.com/hettiger/crannog/internal/pbcopy"
)

var (
	openZed      bool
	openInsecure bool
	openPort     int
	openCopy     bool
)

var openCmd = &cobra.Command{
	Use:   "open [branch]",
	Short: "Open the running crannog of a branch in the browser or in Zed",
	Long: `Opens https://<address> of the running crannog of a branch, by default the
checked-out one, in the browser: its address on its network, which the Mac
reaches. --insecure (-i) opens http://, --port (-p) adds a port. crannog checks
first that something accepts connections there and fails otherwise; which
server answers is up to the crannog's setup.

--zed (-z) opens the repository in the crannog in Zed instead, as a
remote project over SSH. It needs this line at the top of ~/.ssh/config:

  Include ~/.crannog/ssh/config

crannog open prints the URL it opens. With --copy (-c) it copies the URL
to the clipboard instead of opening it, after the same checks.

crannog open never starts a crannog; start it e.g. with crannog checkout -d.`,
	Example: `  crannog open
  crannog open -i -p 8080
  crannog open feature/x -z
  crannog open -cz`,
	Args:              cobra.MaximumNArgs(1),
	ValidArgsFunction: completeFirstArg(startBranches),
	RunE: func(cmd *cobra.Command, args []string) error {
		port := 0
		if cmd.Flags().Changed("port") {
			if openPort < 1 || openPort > 65535 {
				return fmt.Errorf("--port must be between 1 and 65535, not %d", openPort)
			}
			port = openPort
		}
		m, err := crannog.New(newUI(false))
		if err != nil {
			return err
		}
		var url string
		var openIt func() error
		if openZed {
			p, err := m.ZedProject(firstArg(args))
			if err != nil {
				return err
			}
			url, openIt = p.URL(), func() error { return m.OpenZed(p) }
		} else {
			s, err := m.WebServer(firstArg(args), crannog.WebOptions{Insecure: openInsecure, Port: uint16(port)})
			if err != nil {
				return err
			}
			url, openIt = s.URL(), func() error { return m.OpenWeb(s) }
		}
		if _, err := fmt.Fprintln(cmd.OutOrStdout(), url); err != nil {
			return err
		}
		if openCopy {
			return pbcopy.Copy(url)
		}
		return openIt()
	},
}

func init() {
	openCmd.Flags().BoolVarP(&openZed, "zed", "z", false, "open the repository in Zed over SSH instead of the browser")
	openCmd.Flags().BoolVarP(&openInsecure, "insecure", "i", false, "open http:// instead of https://")
	openCmd.Flags().IntVarP(&openPort, "port", "p", 0, "the port of the server in the crannog (default: the scheme's)")
	openCmd.Flags().BoolVarP(&openCopy, "copy", "c", false, "copy the URL to the clipboard instead of opening it")
	openCmd.MarkFlagsMutuallyExclusive("zed", "insecure")
	openCmd.MarkFlagsMutuallyExclusive("zed", "port")
	rootCmd.AddCommand(openCmd)
}
