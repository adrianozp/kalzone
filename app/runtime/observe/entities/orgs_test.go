package entities_test

import (
	"testing"

	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	"github.com/stretchr/testify/require"
)

func Test_MainOrgRoles_AreAdminForAdminsAndNoneForEveryoneElse(t *testing.T) {
	roles := entities.MainOrgRoles([]entities.Person{{Login: "root", Admin: true}, {Login: "bob"}})

	require.Equal(t, map[string]string{"root": "Admin", "bob": "None"}, roles)
}

func Test_LeftoverTeamOrgs_AreTheOrgsNamedLikeATeamOrg(t *testing.T) {
	leftovers := entities.LeftoverTeamOrgs([]entities.Org{{ID: 1, Name: "Main Org."}, {ID: 3, Name: "team-places"}, {ID: 9, Name: "teams"}})

	require.Equal(t, []entities.Org{{ID: 3, Name: "team-places"}}, leftovers)
}
