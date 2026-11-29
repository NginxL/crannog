// Package secret names the secrets of the proxy causeway and decides which
// level of a secret a crannog uses (ADR 0033). It does not store them.
package secret

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/hettiger/crannog/internal/repository"
	"github.com/hettiger/crannog/internal/slug"
)

// namePattern is what a secret's name may look like. The name is the file
// name of the secret in the proxy, /etc/iron-proxy/secrets/<name>.
var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// CheckName fails unless name can name a secret.
func CheckName(name string) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("%q cannot name a secret: use letters, digits, '.', '_' and '-', starting with a letter or digit, at most 128 characters", name)
	}
	return nil
}

// Kind is a level's kind. A more specific kind wins: Crannog over
// Repository over Global.
type Kind int

const (
	Global Kind = iota
	Repository
	Crannog
)

func (k Kind) String() string {
	switch k {
	case Repository:
		return "repository"
	case Crannog:
		return "crannog"
	default:
		return "global"
	}
}

// Level is where a secret is set: globally, for a repository by its id,
// or for a crannog by its repository's id and its branch slug.
type Level struct {
	Kind   Kind
	RepoID string
	Slug   string
}

// GlobalLevel, RepositoryLevel and CrannogLevel return levels.
func GlobalLevel() Level                 { return Level{Kind: Global} }
func RepositoryLevel(id string) Level    { return Level{Kind: Repository, RepoID: id} }
func CrannogLevel(id, slug string) Level { return Level{Kind: Crannog, RepoID: id, Slug: slug} }

// servicePrefix starts the service of every item in crannog's keychain.
const servicePrefix = "crannog "

// Service is the service of the keychain items on the level: "crannog
// global", "crannog repository <id>" or "crannog crannog <id>/<slug>".
// The secret's name is the item's account.
func (l Level) Service() string {
	switch l.Kind {
	case Repository:
		return servicePrefix + "repository " + l.RepoID
	case Crannog:
		return servicePrefix + "crannog " + l.RepoID + "/" + l.Slug
	default:
		return servicePrefix + "global"
	}
}

// ParseService returns the level of a service. Services crannog did not
// write, with an invalid id or slug, are not levels.
func ParseService(s string) (Level, bool) {
	rest, ok := strings.CutPrefix(s, servicePrefix)
	if !ok {
		return Level{}, false
	}
	if rest == "global" {
		return GlobalLevel(), true
	}
	if id, ok := strings.CutPrefix(rest, "repository "); ok && repository.ValidID(id) {
		return RepositoryLevel(id), true
	}
	if r, ok := strings.CutPrefix(rest, "crannog "); ok {
		id, sl, ok := strings.Cut(r, "/")
		if ok && repository.ValidID(id) && slug.Valid(sl) {
			return CrannogLevel(id, sl), true
		}
	}
	return Level{}, false
}

// Applies reports whether the level applies to the crannog with the
// repository id and branch slug. An empty slug stands for no crannog, an
// empty id for no repository.
func (l Level) Applies(id, sl string) bool {
	switch l.Kind {
	case Repository:
		return id != "" && l.RepoID == id
	case Crannog:
		return id != "" && sl != "" && l.RepoID == id && l.Slug == sl
	default:
		return true
	}
}

// Item is a secret set on a level.
type Item struct {
	Level Level
	Name  string
}

// Use is what a crannog uses of one secret: the level that wins and the
// less specific levels it hides.
type Use struct {
	Name  string
	Used  Level
	Other []Level
}

// Resolve returns, sorted by name, the secrets that apply to the crannog
// with the repository id and branch slug (see Applies), each with the
// level it uses: the most specific one.
func Resolve(items []Item, id, sl string) []Use {
	byName := map[string][]Level{}
	for _, it := range items {
		if it.Level.Applies(id, sl) {
			byName[it.Name] = append(byName[it.Name], it.Level)
		}
	}
	uses := make([]Use, 0, len(byName))
	for name, levels := range byName {
		sort.SliceStable(levels, func(i, j int) bool { return levels[i].Kind > levels[j].Kind })
		uses = append(uses, Use{Name: name, Used: levels[0], Other: levels[1:]})
	}
	sort.Slice(uses, func(i, j int) bool { return uses[i].Name < uses[j].Name })
	return uses
}

// UsedLevel returns the level the crannog uses for the secret name, and
// whether it uses one.
func UsedLevel(items []Item, name, id, sl string) (Level, bool) {
	for _, u := range Resolve(items, id, sl) {
		if u.Name == name {
			return u.Used, true
		}
	}
	return Level{}, false
}
