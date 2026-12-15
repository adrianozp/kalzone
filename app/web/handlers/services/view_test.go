package services

import (
	"testing"
	"time"

	"github.com/adrianozp/kalzone/app/iam/authz"
	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
	deploy "github.com/adrianozp/kalzone/app/services/deploy/entities"
	release "github.com/adrianozp/kalzone/app/services/release/entities"
	"github.com/adrianozp/kalzone/app/web"
	"github.com/stretchr/testify/require"
)

var base = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func status(name string, releasedHoursAgo, deployedHoursAgo int) web.ServiceStatus {
	st := web.ServiceStatus{Service: catalog.Service{ID: "id-" + name, Name: name, Slug: name}}
	if releasedHoursAgo >= 0 {
		st.Releases = []release.Release{{CreatedAt: base.Add(-time.Duration(releasedHoursAgo) * time.Hour)}}
	}
	if deployedHoursAgo >= 0 {
		done := base.Add(-time.Duration(deployedHoursAgo) * time.Hour)
		st.Deploys = []deploy.Deployment{{Status: deploy.StatusSucceeded, FinishedAt: &done}}
	}
	return st
}

func names(rs []Row) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, r.Service.Name)
	}
	return out
}

func catalogFixture() []web.ServiceStatus {
	broken := status("worker", 30, 30)
	broken.Problems = []string{"Latest build failed"}
	return []web.ServiceStatus{
		status("api", 5, 40),
		status("web", 1, 50),
		broken,
		status("importer", -1, -1),
		status("search", 20, 2),
	}
}

func sortedNames(sort string) []string {
	return names(rows(catalogFixture(), nil, sort))
}

func Test_Rows_SortByAttentionPutsBrokenFirstThenName(t *testing.T) {
	require.Equal(t, []string{"worker", "api", "importer", "search", "web"}, sortedNames(sortAttention))
}

func Test_Rows_SortByReleaseIsNewestFirstAndUnreleasedLast(t *testing.T) {
	require.Equal(t, []string{"web", "api", "search", "worker", "importer"}, sortedNames(sortRelease))
}

func Test_Rows_SortByDeployIsNewestFirstAndNeverDeployedLast(t *testing.T) {
	require.Equal(t, []string{"search", "worker", "api", "web", "importer"}, sortedNames(sortDeploy))
}

func Test_Rows_SortByName(t *testing.T) {
	require.Equal(t, []string{"api", "importer", "search", "web", "worker"}, sortedNames(sortName))
}

func Test_View_FallsBackToAttentionForAnUnknownSortOrEmptyCookie(t *testing.T) {
	require.Equal(t, sortAttention, decodeView("sort=bogus").Sort)
	require.Equal(t, sortAttention, decodeView("").Sort)
}

func Test_Rows_CarryTheViewersRoleOnEachService(t *testing.T) {
	got := rows(catalogFixture(), map[string]authz.Role{"id-api": authz.RoleMaintainer, "id-web": authz.RoleViewer}, sortName)

	require.Equal(t, authz.RoleMaintainer, got[0].Role)
	require.Equal(t, authz.Role(""), got[1].Role)
	require.Equal(t, authz.RoleViewer, got[3].Role)
}

func Test_View_RoundTripsThroughItsCookieValue(t *testing.T) {
	require.Equal(t, sortDeploy, decodeView(newView(sortDeploy).Encode()).Sort)
}
