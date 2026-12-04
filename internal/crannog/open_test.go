package crannog

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/open"
	"github.com/hettiger/crannog/internal/runtime"
)

// crannog open finds the server at the address of a running crannog, only
// if something answers there, and opens it in the browser.
func TestWebServer(t *testing.T) {
	f := newFixture(t)
	_, err := f.m.WebServer("", WebOptions{})
	assert.EqualError(t, err, "there is no crannog for main")

	tg := f.existing("main", defaultSetup(t))
	_, err = f.m.WebServer("", WebOptions{})
	assert.EqualError(t, err, "the crannog of main is not running; start it with: crannog checkout -d main")
	assert.Empty(t, f.rt.callsWith("start"), "never starts a crannog")

	f.rt.containers[tg.names.Container].State = runtime.StateRunning
	ip := f.rt.containers[tg.names.Container].IPv4On(tg.names.Network)
	require.NotEmpty(t, ip)
	_, err = f.m.WebServer("", WebOptions{})
	assert.EqualError(t, err, "nothing answers on https://"+ip)
	_, err = f.m.WebServer("", WebOptions{Insecure: true, Port: 8080})
	assert.EqualError(t, err, "nothing answers on http://"+ip+":8080")

	f.tcp.answers = true
	var urls []string
	for _, o := range []WebOptions{{}, {Insecure: true}, {Port: 8080}} {
		s, err := f.m.WebServer("main", o)
		require.NoError(t, err)
		urls = append(urls, s.URL())
		require.NoError(t, f.m.OpenWeb(s))
	}
	assert.Equal(t, []string{"https://" + ip, "http://" + ip, "https://" + ip + ":8080"}, urls)
	assert.Equal(t, urls, f.opener.opened)
	a := netip.MustParseAddr(ip)
	assert.Equal(t, []netip.AddrPort{
		netip.AddrPortFrom(a, 443), netip.AddrPortFrom(a, 8080),
		netip.AddrPortFrom(a, 443), netip.AddrPortFrom(a, 80), netip.AddrPortFrom(a, 8080),
	}, f.tcp.checked, "the default port of the scheme")
	assert.Empty(t, f.out.String())
}

// crannog open --mysql and --postgres find the database server at the
// address of a running crannog, only if something answers on its port, and
// open it in a database client.
func TestDatabaseServer(t *testing.T) {
	f := newFixture(t)
	_, err := f.m.DatabaseServer("", open.MySQL, 0)
	assert.EqualError(t, err, "there is no crannog for main")

	tg := f.existing("main", defaultSetup(t))
	_, err = f.m.DatabaseServer("", open.MySQL, 0)
	assert.EqualError(t, err, "the crannog of main is not running; start it with: crannog checkout -d main")
	assert.Empty(t, f.rt.callsWith("start"), "never starts a crannog")

	f.rt.containers[tg.names.Container].State = runtime.StateRunning
	ip := f.rt.containers[tg.names.Container].IPv4On(tg.names.Network)
	require.NotEmpty(t, ip)
	_, err = f.m.DatabaseServer("", open.MySQL, 0)
	assert.EqualError(t, err, "nothing answers on mysql://root@"+ip+":3306")
	_, err = f.m.DatabaseServer("", open.Postgres, 5433)
	assert.EqualError(t, err, "nothing answers on postgres://postgres@"+ip+":5433")

	f.tcp.answers = true
	var urls []string
	for _, s := range []struct {
		db   open.Database
		port uint16
	}{{open.MySQL, 0}, {open.Postgres, 0}, {open.MySQL, 3307}} {
		s, err := f.m.DatabaseServer("main", s.db, s.port)
		require.NoError(t, err)
		urls = append(urls, s.URL())
		require.NoError(t, f.m.OpenDatabase(s))
	}
	assert.Equal(t, []string{"mysql://root@" + ip + ":3306", "postgres://postgres@" + ip + ":5432", "mysql://root@" + ip + ":3307"}, urls)
	assert.Equal(t, urls, f.opener.opened)
	a := netip.MustParseAddr(ip)
	assert.Equal(t, []netip.AddrPort{
		netip.AddrPortFrom(a, 3306), netip.AddrPortFrom(a, 5433),
		netip.AddrPortFrom(a, 3306), netip.AddrPortFrom(a, 5432), netip.AddrPortFrom(a, 3307),
	}, f.tcp.checked, "the default port of the database")
	assert.Empty(t, f.out.String())
}

// crannog open --zed opens the repository in a running crannog, after the
// same checks as crannog ssh.
func TestZedProject(t *testing.T) {
	f := newFixture(t)
	_, err := f.m.ZedProject("")
	assert.EqualError(t, err, "there is no crannog for main")

	tg := f.existing("main", defaultSetup(t))
	_, err = f.m.ZedProject("")
	assert.EqualError(t, err, "the crannog of main is not running; start it with: crannog checkout -d main")

	f.rt.containers[tg.names.Container].State = runtime.StateRunning
	require.NoError(t, f.m.prepareSSH(tg))
	_, err = f.m.ZedProject("")
	assert.ErrorContains(t, err, "Include ~/.crannog/ssh/config", "without the Include")

	f.ssh.config["proxycommand"] = []string{"/usr/local/bin/crannog ssh-proxy --container-cli /usr/local/bin/container " + f.m.Repo.ID + " " + tg.names.Slug}
	p, err := f.m.ZedProject("main")
	require.NoError(t, err)
	assert.Equal(t, "zed://ssh/"+tg.names.Container+f.m.Repo.PathInCrannog(), p.URL())
	require.NoError(t, f.m.OpenZed(p))
	assert.Equal(t, []string{"zed " + tg.names.Container + " " + f.m.Repo.PathInCrannog()}, f.opener.opened)
	assert.Empty(t, f.tcp.checked, "no server check for Zed")
}

// crannog ssh --host and --path print, for a crannog that need not run.
func TestSSHAddress(t *testing.T) {
	f := newFixture(t)
	_, _, err := f.m.SSHAddress("")
	assert.EqualError(t, err, "there is no crannog for main")

	tg := f.existing("main", defaultSetup(t))
	host, dir, err := f.m.SSHAddress("main")
	require.NoError(t, err)
	assert.Equal(t, tg.names.Container, host)
	assert.Equal(t, f.m.Repo.PathInCrannog(), dir)
	assert.Empty(t, f.rt.calls, "asks nothing of the runtime")
}
