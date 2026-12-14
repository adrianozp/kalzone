package tests

import (
	"net/http"
	"strings"
	"testing"

	"github.com/adrianozp/kalzone/internal/integration"
	"github.com/stretchr/testify/require"
)

type incidentView struct {
	ID       string   `json:"id"`
	Service  string   `json:"service"`
	Alert    string   `json:"alert"`
	Services []string `json:"services"`
	Status   string   `json:"status"`
	Report   string   `json:"report"`
	Actions  []string `json:"actions"`
	TokenID  string   `json:"token_id"`
	EndedAt  string   `json:"ended_at"`
}

type incidentPage struct {
	Items      []incidentView `json:"items"`
	NextCursor string         `json:"next_cursor"`
}

func openIncident(t *testing.T, c *integration.Client) incidentView {
	t.Helper()
	var i incidentView
	body := map[string]any{"service": "places-api", "environment": "prod", "alert": "HighErrorRate"}
	c.MustJSON(t, http.MethodPost, "/api/v1/incidents", body, http.StatusCreated, &i)
	return i
}

func Test_AnIncidentIsOpenedFinishedAndRead(t *testing.T) {
	s, p := setupPlaces(t)
	healer := remediator(t, s, p)
	var done, read incidentView

	opened := openIncident(t, healer)
	finish := map[string]any{"status": "fixed", "report": "restarted the pod", "actions": []string{"restart places-api"}}
	healer.MustJSON(t, http.MethodPatch, "/api/v1/incidents/"+opened.ID, finish, http.StatusOK, &done)
	p.bob.MustJSON(t, http.MethodGet, "/api/v1/incidents/"+opened.ID, nil, http.StatusOK, &read)

	require.Equal(t, "investigating", opened.Status)
	require.Equal(t, "places-api", opened.Service)
	require.NotEmpty(t, opened.TokenID)
	require.Equal(t, "fixed", read.Status)
	require.Equal(t, []string{"restart places-api"}, read.Actions)
	require.Equal(t, done.EndedAt, read.EndedAt)
	require.NotEmpty(t, read.EndedAt)
}

func Test_WhoamiNamesTheTokenAnIncidentRecords(t *testing.T) {
	s, p := setupPlaces(t)
	healer := remediator(t, s, p)
	var me whoami

	opened := openIncident(t, healer)
	healer.MustJSON(t, http.MethodGet, "/api/v1/whoami", nil, http.StatusOK, &me)

	require.Equal(t, opened.TokenID, me.Token.ID)
}

func Test_FinishingTwiceConflicts(t *testing.T) {
	s, p := setupPlaces(t)
	healer := remediator(t, s, p)
	opened := openIncident(t, healer)
	finish := map[string]any{"status": "escalated", "report": "needs a human"}
	healer.MustJSON(t, http.MethodPatch, "/api/v1/incidents/"+opened.ID, finish, http.StatusOK, nil)

	again := healer.Do(t, http.MethodPatch, "/api/v1/incidents/"+opened.ID, finish)

	require.Equal(t, http.StatusConflict, again.Status, again.Body)
}

func Test_OnlyAMaintainerOfTheServiceOpensAProdIncident(t *testing.T) {
	s, p := setupPlaces(t)
	body := map[string]any{"service": "places-api", "environment": "prod", "alert": "Down"}

	outsider := agentFor(t, s, p.eve, tokenBody("healer", "read", "remediate")).Do(t, http.MethodPost, "/api/v1/incidents", body)
	dev := agentFor(t, s, p.bob, tokenBody("healer", "read", "remediate")).Do(t, http.MethodPost, "/api/v1/incidents", body)
	maintainer := agentFor(t, s, p.mia, tokenBody("healer", "read", "remediate")).Do(t, http.MethodPost, "/api/v1/incidents", body)

	require.Equal(t, http.StatusForbidden, outsider.Status, outsider.Body)
	require.Equal(t, http.StatusForbidden, dev.Status, dev.Body)
	require.Equal(t, http.StatusCreated, maintainer.Status, maintainer.Body)
}

func Test_AReadTokenCannotWriteIncidents(t *testing.T) {
	s, p := setupPlaces(t)
	reader := agentFor(t, s, p.mia, tokenBody("reader", "read"))
	opened := openIncident(t, remediator(t, s, p))
	body := map[string]any{"service": "places-api", "environment": "prod", "alert": "Down"}

	create := reader.Do(t, http.MethodPost, "/api/v1/incidents", body)
	finish := reader.Do(t, http.MethodPatch, "/api/v1/incidents/"+opened.ID, map[string]any{"status": "fixed"})
	read := reader.Do(t, http.MethodGet, "/api/v1/incidents/"+opened.ID, nil)

	require.Equal(t, http.StatusForbidden, create.Status, create.Body)
	require.Contains(t, create.Body, `"required_scope":"remediate"`)
	require.Equal(t, http.StatusForbidden, finish.Status, finish.Body)
	require.Equal(t, http.StatusOK, read.Status, read.Body)
}

func Test_ListingFiltersByServiceAndStatusAndHidesTheRest(t *testing.T) {
	s, p := setupPlaces(t)
	healer := remediator(t, s, p)
	first, second := openIncident(t, healer), openIncident(t, healer)
	healer.MustJSON(t, http.MethodPatch, "/api/v1/incidents/"+first.ID, map[string]any{"status": "failed"}, http.StatusOK, nil)
	var all, failed, outsider incidentPage

	p.bob.MustJSON(t, http.MethodGet, "/api/v1/incidents?service=places-api", nil, http.StatusOK, &all)
	p.bob.MustJSON(t, http.MethodGet, "/api/v1/incidents?status=failed", nil, http.StatusOK, &failed)
	p.eve.MustJSON(t, http.MethodGet, "/api/v1/incidents", nil, http.StatusOK, &outsider)

	require.Equal(t, []string{second.ID, first.ID}, []string{all.Items[0].ID, all.Items[1].ID})
	require.Len(t, failed.Items, 1)
	require.Equal(t, first.ID, failed.Items[0].ID)
	require.Empty(t, outsider.Items)
}

func Test_ListingPagesWithACursor(t *testing.T) {
	s, p := setupPlaces(t)
	healer := remediator(t, s, p)
	openIncident(t, healer)
	openIncident(t, healer)
	var first, second incidentPage

	p.bob.MustJSON(t, http.MethodGet, "/api/v1/incidents?limit=1", nil, http.StatusOK, &first)
	p.bob.MustJSON(t, http.MethodGet, "/api/v1/incidents?limit=1&cursor="+first.NextCursor, nil, http.StatusOK, &second)

	require.NotEmpty(t, first.NextCursor)
	require.Len(t, second.Items, 1)
	require.NotEqual(t, first.Items[0].ID, second.Items[0].ID)
	require.Empty(t, second.NextCursor)
}

func Test_ABigReportIsRefusedWithAFieldHint(t *testing.T) {
	s, p := setupPlaces(t)
	healer := remediator(t, s, p)
	opened := openIncident(t, healer)
	body := map[string]any{"status": "fixed", "report": strings.Repeat("x", 16*1024+1)}

	resp := healer.Do(t, http.MethodPatch, "/api/v1/incidents/"+opened.ID, body)

	require.Equal(t, http.StatusBadRequest, resp.Status, resp.Body)
	require.Contains(t, resp.Body, `"field":"report"`)
	require.Contains(t, resp.Body, "hint")
}

func Test_ARelatedServiceWithoutARoleIsRefused(t *testing.T) {
	s, p := setupPlaces(t)
	p.root.MustJSON(t, http.MethodPost, "/api/v1/services", reviewsService(), http.StatusCreated, nil)
	body := map[string]any{"service": "places-api", "environment": "prod", "alert": "Down", "services": []string{"reviews-api"}}

	resp := agentFor(t, s, p.mia, tokenBody("healer", "read", "remediate")).Do(t, http.MethodPost, "/api/v1/incidents", body)

	require.Equal(t, http.StatusBadRequest, resp.Status, resp.Body)
	require.Contains(t, resp.Body, `"field":"services"`)
}

func Test_IncidentWritesAreAudited(t *testing.T) {
	s, p := setupPlaces(t)
	healer := remediator(t, s, p)
	opened := openIncident(t, healer)
	healer.MustJSON(t, http.MethodPatch, "/api/v1/incidents/"+opened.ID, map[string]any{"status": "fixed"}, http.StatusOK, nil)
	var trail auditEvents

	p.root.MustJSON(t, http.MethodGet, "/api/v1/audit?service=places-api", nil, http.StatusOK, &trail)

	require.Equal(t, "incident.finished", trail.Events[0].Action)
	require.Equal(t, "incident.created", trail.Events[1].Action)
}
