package secret

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

const (
	id      = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	otherID = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
	slugA   = "feature-x-1a2b3c4d"
	slugB   = "main-5e6f7a8b"
)

func TestCheckName(t *testing.T) {
	for _, ok := range []string{"github-token", "NPM_TOKEN", "a", "stripe.key", "0", strings.Repeat("a", 128)} {
		assert.NoError(t, CheckName(ok), ok)
	}
	for _, bad := range []string{"", ".hidden", "-x", "_x", "a/b", "../x", "a b", "ü", "a\nb", strings.Repeat("a", 129)} {
		assert.Error(t, CheckName(bad), bad)
	}
}

func TestServicesRoundTrip(t *testing.T) {
	for _, l := range []Level{GlobalLevel(), RepositoryLevel(id), CrannogLevel(id, slugA)} {
		got, ok := ParseService(l.Service())
		assert.True(t, ok, l.Service())
		assert.Equal(t, l, got)
	}
	assert.Equal(t, "crannog global", GlobalLevel().Service())
	assert.Equal(t, "crannog repository "+id, RepositoryLevel(id).Service())
	assert.Equal(t, "crannog crannog "+id+"/"+slugA, CrannogLevel(id, slugA).Service())
}

// Services crannog did not write are no levels: they never name a
// repository or crannog.
func TestParseServiceRefusesOthers(t *testing.T) {
	for _, s := range []string{
		"", "crannog keychain", "global", "crannog global ", "crannog repository abc",
		"crannog repository " + strings.ToUpper(id), "crannog crannog " + id,
		"crannog crannog " + id + "/../x", "crannog crannog " + id + "/" + slugA + "/x",
	} {
		_, ok := ParseService(s)
		assert.False(t, ok, s)
	}
}

func TestResolve(t *testing.T) {
	items := []Item{
		{GlobalLevel(), "github-token"},
		{RepositoryLevel(id), "github-token"},
		{CrannogLevel(id, slugA), "github-token"},
		{GlobalLevel(), "npm-token"},
		{RepositoryLevel(id), "stripe-key"},
		{RepositoryLevel(otherID), "other-repo"},
		{CrannogLevel(id, slugB), "other-crannog"},
	}

	assert.Equal(t, []Use{
		{Name: "github-token", Used: CrannogLevel(id, slugA), Other: []Level{RepositoryLevel(id), GlobalLevel()}},
		{Name: "npm-token", Used: GlobalLevel(), Other: []Level{}},
		{Name: "stripe-key", Used: RepositoryLevel(id), Other: []Level{}},
	}, Resolve(items, id, slugA))

	// Without a crannog: global and the repository only.
	assert.Equal(t, []Use{
		{Name: "github-token", Used: RepositoryLevel(id), Other: []Level{GlobalLevel()}},
		{Name: "npm-token", Used: GlobalLevel(), Other: []Level{}},
		{Name: "stripe-key", Used: RepositoryLevel(id), Other: []Level{}},
	}, Resolve(items, id, ""))

	// Outside a repository: global only.
	assert.Equal(t, []Use{
		{Name: "github-token", Used: GlobalLevel(), Other: []Level{}},
		{Name: "npm-token", Used: GlobalLevel(), Other: []Level{}},
	}, Resolve(items, "", ""))

	l, ok := UsedLevel(items, "github-token", id, slugB)
	assert.True(t, ok)
	assert.Equal(t, RepositoryLevel(id), l)
	_, ok = UsedLevel(items, "stripe-key", otherID, slugA)
	assert.False(t, ok)
}
