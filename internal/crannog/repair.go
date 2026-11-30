package crannog

import (
	"errors"

	"github.com/hettiger/crannog/internal/git"
	"github.com/hettiger/crannog/internal/naming"
	"github.com/hettiger/crannog/internal/runtime"
	"github.com/hettiger/crannog/internal/session"
	"github.com/hettiger/crannog/internal/ui"
)

// SelfRepair stops the repository's running crannogs that have no session
// and removes crannog remotes whose crannog is not running (ADR 0019).
// Crannogs whose lock is held are skipped. Problems are printed as
// warnings; Ctrl-C during a stop ends self-repair and is returned, so
// that the command ends too (ADR 0034).
func (m *Manager) SelfRepair() error {
	err := m.selfRepair()
	if errors.Is(err, ui.ErrInterrupted) {
		return ui.ErrInterrupted
	}
	if err != nil {
		m.UI.Warn("Self-repair: %v", err)
	}
	return nil
}

func (m *Manager) selfRepair() error {
	containers, err := m.list(naming.Prefix(m.Repo.ID8()))
	if err != nil {
		return err
	}
	running := map[string]bool{}
	for _, c := range containers {
		running[c.Name] = c.State == runtime.StateRunning
	}
	remotes, err := m.crannogRemotes()
	if err != nil {
		return err
	}

	slugs := map[string]bool{}
	for s := range remotes {
		slugs[s] = true
	}
	dirs, err := m.hostDirSlugs(m.Repo.ID)
	if err != nil {
		return err
	}
	for _, s := range dirs {
		slugs[s] = true
	}

	var errs []error
	for s := range slugs {
		n := naming.New(m.Repo.ID8(), s)
		d := newHostDir(m.CrannogHome, m.Repo.ID, s)
		ok, err := d.exists()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !ok {
			// A remote without a crannog directory.
			if remotes[s] && !running[n.Container] {
				errs = append(errs, m.removeRemote(n))
			}
			continue
		}
		lock, err := d.tryLock()
		if errors.Is(err, session.ErrLocked) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		err = m.repairOne(n, d, running, remotes[s])
		lock.Unlock()
		if errors.Is(err, ui.ErrInterrupted) {
			return err
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// repairOne repairs one crannog. The caller holds its lock.
func (m *Manager) repairOne(n naming.Names, d HostDir, running map[string]bool, hasRemote bool) error {
	sessions, err := d.sessions(true)
	if err != nil {
		return err
	}
	if sessions == 0 && (running[n.Container] || running[n.Proxy]) {
		branch, _ := d.Branch()
		t := &target{branch: branch, repoID: m.Repo.ID, names: n, dir: d}
		m.UI.Info("The crannog of %s runs without a session", ui.Branch(branch))
		return m.stop(t)
	}
	if hasRemote && !running[n.Container] {
		return m.removeRemote(n)
	}
	return nil
}

// crannogRemotes returns the slugs of the remotes crannog-<slug> with the
// URL crannog::<slug>. Other remotes are the user's.
func (m *Manager) crannogRemotes() (map[string]bool, error) {
	urls, err := git.RemoteURLs(m.Repo.Dir)
	if err != nil {
		return nil, err
	}
	slugs := map[string]bool{}
	for name, url := range urls {
		s, ok := naming.SlugFromURL(url)
		if ok && name == naming.RemotePrefix+s {
			slugs[s] = true
		}
	}
	return slugs, nil
}
