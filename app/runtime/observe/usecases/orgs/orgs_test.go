package orgs_test

import (
	"context"
	"testing"

	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	"github.com/adrianozp/kalzone/app/runtime/observe/usecases/orgs"
	"github.com/stretchr/testify/require"
)

var ctx = context.Background()

type grafana struct {
	enabled bool
	orgs    map[string]int
	members map[string]string
	users   map[string]bool
}

func newGrafana() *grafana {
	return &grafana{enabled: true, orgs: map[string]int{"Main Org.": 1}, members: map[string]string{"admin": "Admin"}, users: map[string]bool{}}
}

func (g *grafana) Enabled() bool      { return g.enabled }
func (g *grafana) AdminLogin() string { return "admin" }

func (g *grafana) Orgs(context.Context) ([]entities.Org, error) {
	all := []entities.Org{}
	for name, id := range g.orgs {
		all = append(all, entities.Org{ID: id, Name: name})
	}
	return all, nil
}

func (g *grafana) DeleteOrg(_ context.Context, id int) error {
	for name, orgID := range g.orgs {
		if orgID == id {
			delete(g.orgs, name)
		}
	}
	return nil
}

func (g *grafana) EnsureUser(_ context.Context, p entities.Person) error {
	g.users[p.Login] = true
	return nil
}

func (g *grafana) Members(context.Context, int) ([]entities.OrgMember, error) {
	members := []entities.OrgMember{}
	for login, role := range g.members {
		members = append(members, entities.OrgMember{UserID: len(login), Login: login, Role: role})
	}
	return members, nil
}

func (g *grafana) SetRole(_ context.Context, _, userID int, role string) error {
	for login := range g.members {
		if len(login) == userID {
			g.members[login] = role
		}
	}
	return nil
}

type roster []entities.Person

func (r roster) People(context.Context) ([]entities.Person, error) { return r, nil }

var people = roster{{Login: "bob"}, {Login: "root", Admin: true}, {Login: "newcomer"}}

func Test_Sync_CreatesEveryPersonAndLetsOnlyAdminsReadTheMainOrg(t *testing.T) {
	g := newGrafana()
	g.members["bob"], g.members["root"], g.members["stranger"] = "Viewer", "Viewer", "Editor"

	require.NoError(t, orgs.NewOrgsUsecase(g, people).Sync(ctx))

	require.Equal(t, map[string]string{"admin": "Admin", "bob": "None", "root": "Admin", "stranger": "None"}, g.members)
	require.True(t, g.users["newcomer"])
}

func Test_Sync_DeletesLeftoverTeamOrgsButNeverOthers(t *testing.T) {
	g := newGrafana()
	g.orgs["team-places"], g.orgs["Someone's org"] = 3, 50

	require.NoError(t, orgs.NewOrgsUsecase(g, people).Sync(ctx))

	require.Equal(t, map[string]int{"Main Org.": 1, "Someone's org": 50}, g.orgs)
}

func Test_Sync_DoesNothingWithoutGrafana(t *testing.T) {
	off := newGrafana()
	off.enabled = false
	off.orgs["team-places"] = 3

	require.NoError(t, orgs.NewOrgsUsecase(off, people).Sync(ctx))

	require.Len(t, off.orgs, 2)
	require.Empty(t, off.users)
}
