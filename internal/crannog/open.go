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
	ip, err := m.address(branchArg)
	if err != nil {
		return WebServer{}, err
	}
	s := WebServer{insecure: o.Insecure, ip: ip, port: o.Port}
	port := o.Port
	if port == 0 {
		port = 443
		if o.Insecure {
			port = 80
		}
	}
	if err := m.checkAnswers(netip.AddrPortFrom(ip, port), s.URL()); err != nil {
		return WebServer{}, err
	}
	return s, nil
}

// OpenWeb opens a crannog's server in the browser.
func (m *Manager) OpenWeb(s WebServer) error {
	return m.Opener.Web(s.insecure, s.ip, s.port)
}

// DatabaseServer is a database server in a running crannog that accepts
// connections.
type DatabaseServer struct {
	db   open.Database
	ip   netip.Addr
	port uint16
}

// URL returns the server's URL for a database client.
func (s DatabaseServer) URL() string { return open.DatabaseURL(s.db, s.ip, s.port) }

// DatabaseServer returns the database server at the address of the
// running crannog of a start branch, on port or by default the database's
// default port, if something accepts connections there.
func (m *Manager) DatabaseServer(branchArg string, db open.Database, port uint16) (DatabaseServer, error) {
	ip, err := m.address(branchArg)
	if err != nil {
		return DatabaseServer{}, err
	}
	if port == 0 {
		port = db.DefaultPort()
	}
	s := DatabaseServer{db: db, ip: ip, port: port}
	if err := m.checkAnswers(netip.AddrPortFrom(ip, port), s.URL()); err != nil {
		return DatabaseServer{}, err
	}
	return s, nil
}

// OpenDatabase opens a crannog's database server in a database client.
func (m *Manager) OpenDatabase(s DatabaseServer) error {
	return m.Opener.Database(s.db, s.ip, s.port)
}

// address returns the address of the running crannog of a start branch on
// its network, which the Mac reaches.
func (m *Manager) address(branchArg string) (netip.Addr, error) {
	t, err := m.crannogOf(branchArg)
	if err != nil {
		return netip.Addr{}, err
	}
	st, err := m.status(t.names)
	if err != nil {
		return netip.Addr{}, err
	}
	if !st.running() {
		return netip.Addr{}, errNotRunning(t.branch, "")
	}
	ip, err := netip.ParseAddr(st.crannog.IPv4On(t.names.Network))
	if err != nil {
		return netip.Addr{}, fmt.Errorf("the crannog of %s has no address on its network %s", t.branch, t.names.Network)
	}
	return ip, nil
}

// checkAnswers returns an error naming url unless something accepts a TCP
// connection on addr within tcpCheckTimeout.
func (m *Manager) checkAnswers(addr netip.AddrPort, url string) error {
	ctx, cancel := context.WithTimeout(context.Background(), tcpCheckTimeout)
	defer cancel()
	if err := m.TCPChecker.Accepts(ctx, addr); err != nil {
		return fmt.Errorf("nothing answers on %s", url)
	}
	return nil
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
