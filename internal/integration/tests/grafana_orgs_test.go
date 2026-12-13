package tests

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const waitSync = 5 * time.Second

func Test_AdminsAreAdminsOfTheMainOrgAndEveryoneElseHasNoRole(t *testing.T) {
	s, p := setupPlaces(t)
	s.Grafana.SetMember(1, "bob", "Viewer")

	p.mia.MustJSON(t, http.MethodPatch, "/api/v1/services/places-api", map[string]string{"description": "places"}, http.StatusOK, nil)

	require.Eventually(t, func() bool { return s.Grafana.Members(1)["bob"] == "None" }, waitSync, 50*time.Millisecond)
	require.Equal(t, "Admin", s.Grafana.Members(1)["root"])
	require.Eventually(t, func() bool { return s.Grafana.OrgDashboards(1)["platform-places-api"] }, waitSync, 50*time.Millisecond)
}

func Test_TheSyncDeletesLeftoverTeamOrgs(t *testing.T) {
	s, p := setupPlaces(t)
	s.Grafana.AddOrg("team-places")

	p.mia.MustJSON(t, http.MethodPatch, "/api/v1/services/places-api", map[string]string{"description": "places"}, http.StatusOK, nil)

	require.Eventually(t, func() bool { _, ok := s.Grafana.OrgID("team-places"); return !ok }, waitSync, 50*time.Millisecond)
	_, main := s.Grafana.OrgID("Main Org.")
	require.True(t, main)
}

func Test_TheEnvironmentPageEmbedsTheMainOrgForAdminsOnly(t *testing.T) {
	_, p := setupPlaces(t)

	admin := p.root.Do(t, http.MethodGet, "/services/places-api/env/dev", nil)
	dev := p.bob.Do(t, http.MethodGet, "/services/places-api/env/dev", nil)

	require.Equal(t, http.StatusOK, admin.Status)
	require.Contains(t, admin.Body, `/grafana/d-solo/platform-places-api?orgId=1&panelId=1&var-env=dev`)
	cpu := strings.Index(admin.Body, `orgId=1&panelId=5&`)
	memory := strings.Index(admin.Body, `orgId=1&panelId=4&`)
	latency := strings.Index(admin.Body, `orgId=1&panelId=3&`)
	requests := strings.Index(admin.Body, `orgId=1&panelId=1&`)
	require.True(t, cpu >= 0 && cpu < memory && memory < latency && latency < requests, "panels out of order")
	require.Contains(t, admin.Body, `/grafana/d/platform-places-api?orgId=1&var-env=dev`)
	require.Equal(t, http.StatusOK, dev.Status)
	require.NotContains(t, dev.Body, "/grafana/")
}

func Test_TheDatabasePageEmbedsTheDatabaseDashboardForAdmins(t *testing.T) {
	_, p, _ := setupDatabases(t)
	p.root.Form(t, "/resources/databases", databaseForm(p.root.CSRFToken))

	page := p.root.Do(t, http.MethodGet, databasePage, nil)

	require.Equal(t, http.StatusOK, page.Status, page.Body)
	require.Contains(t, page.Body, `/grafana/d-solo/kalzone-database?from=now-6h&amp;orgId=1&amp;panelId=4`)
	require.Contains(t, page.Body, "var-schema="+devSchema)
	require.Contains(t, page.Body, "var-user=kz_"+devSchema)
	require.Contains(t, page.Body, `class="panels panels-3"`)
	require.Contains(t, page.Body, `/grafana/d/kalzone-database?orgId=1&amp;var-schema=`+devSchema)
}

func Test_TheQueuePageEmbedsTheQueueDashboardForAdminsOnly(t *testing.T) {
	_, p := setupQueue(t)
	q := createQueue(t, p.bob, "dev", http.StatusCreated)

	admin := p.root.Do(t, http.MethodGet, "/resources/queues/dev/place-import", nil)
	dev := p.bob.Do(t, http.MethodGet, "/resources/queues/dev/place-import", nil)

	require.Equal(t, http.StatusOK, admin.Status, admin.Body)
	require.Contains(t, admin.Body, `/grafana/d-solo/kalzone-queue?from=now-6h&amp;orgId=1&amp;panelId=1`)
	require.Contains(t, admin.Body, `/grafana/d/kalzone-queue?orgId=1&amp;var-queue_id=`+q.ID)
	require.Equal(t, http.StatusOK, dev.Status, dev.Body)
	require.NotContains(t, dev.Body, "/grafana/")
}
