package crannog

import (
	"context"
	"fmt"
	"net/netip"
	"time"

	"github.com/hettiger/crannog/internal/open"
)

// tcpCheckTimeout bounds the check that a server answers.
const tcpCheckTimeout = 2 * time.Second

// WebOptions are the options of crannog open for the browser.
type WebOptions struct {
	// Insecure opens http instead of https.
	Insecure bool
	// Port is the server's port; 0 is the scheme's default.
	Port uint16
}

// WebServer is a server in a running crannog that accepts connections.
type WebServer struct {
	insecure bool
	ip       netip.Addr
	port     uint16
}

// URL returns the server's URL.
func (s WebServer) URL() string { return open.WebURL(s.insecure, s.ip, s.port) }

// WebServer returns the server at the address of the running crannog of
// a start branch, if something accepts connections there.
func (m *Manager) WebServer(branchArg string, o WebOptions) (WebServer, error) {
	t, err := m.crannogOf(branchArg)
	if err != nil {
		return WebServer{}, err
	}
	st, err := m.status(t.names)
	if err != nil {
		return WebServer{}, err
	}
	if !st.running() {
		return WebServer{}, errNotRunning(t.branch, "")
	}
	ip, err := netip.ParseAddr(st.crannog.IPv4On(t.names.Network))
	if err != nil {
		return WebServer{}, fmt.Errorf("the crannog of %s has no address on its network %s", t.branch, t.names.Network)
	}
	s := WebServer{insecure: o.Insecure, ip: ip, port: o.Port}
	port := o.Port
	if port == 0 {
		port = 443
		if o.Insecure {
			port = 80
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), tcpCheckTimeout)
	defer cancel()
	if err := m.TCPChecker.Accepts(ctx, netip.AddrPortFrom(ip, port)); err != nil {
		return WebServer{}, fmt.Errorf("nothing answers on %s", s.URL())
	}
	return s, nil
}

// OpenWeb opens a crannog's server in the browser.
func (m *Manager) OpenWeb(s WebServer) error {
	return m.Opener.Web(s.insecure, s.ip, s.port)
}

// ZedProject is the repository in a running crannog that the user's ssh
// reaches, as Zed opens it.
type ZedProject struct {
	host, dir string
}

// URL returns Zed's URL of the project.
func (p ZedProject) URL() string { return open.ZedSSHURL(p.host, p.dir) }

// ZedProject returns the repository in the running crannog of a start
// branch, after the same checks as crannog ssh.
func (m *Manager) ZedProject(branchArg string) (ZedProject, error) {
	t, err := m.sshTarget(branchArg)
	if err != nil {
		return ZedProject{}, err
	}
	return ZedProject{host: t.names.Container, dir: m.Repo.PathInCrannog()}, nil
}

// OpenZed opens a project in Zed.
func (m *Manager) OpenZed(p ZedProject) error {
	return m.Opener.ZedSSH(p.host, p.dir)
}

// SSHAddress returns the SSH host of the crannog of a start branch and
// the path of the repository in it. The crannog need not run.
func (m *Manager) SSHAddress(branchArg string) (host, dir string, err error) {
	t, err := m.crannogOf(branchArg)
	if err != nil {
		return "", "", err
	}
	return t.names.Container, m.Repo.PathInCrannog(), nil
}
