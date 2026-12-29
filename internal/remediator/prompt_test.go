package remediator_test

import (
	"strings"
	"testing"

	"github.com/adrianozp/kalzone/internal/remediator"
	"github.com/stretchr/testify/require"
)

func Test_Prompt_NamesTheAlertAndCarriesTheGroup(t *testing.T) {
	g := remediator.Group{Key: "k", Alerts: []remediator.Alert{
		{Name: "High p95 latency", Service: "otel-frontend-proxy", Environment: "prod", Summary: "p95 above 1s"},
		{Name: "Container CPU throttled", Service: "otel-astronomy-db", Environment: "prod"},
	}}

	prompt, err := remediator.Prompt(g)

	require.NoError(t, err)
	require.Contains(t, prompt, `Alert "High p95 latency" fired on service otel-frontend-proxy in environment prod`)
	require.Contains(t, prompt, `"summary": "p95 above 1s"`)
	require.Contains(t, prompt, `"service": "otel-astronomy-db"`)
	require.Contains(t, prompt, "createIncident with service otel-frontend-proxy, environment prod")
}

func Test_Prompt_NeverMentionsTheFaultLevers(t *testing.T) {
	prompt, err := remediator.Prompt(group("k"))

	require.NoError(t, err)
	for _, word := range []string{"flag", "chaos", "load generator", "locust"} {
		require.NotContains(t, strings.ToLower(prompt), word)
	}
}

func Test_Prompt_EscalatesAnActionThatNeedsApproval(t *testing.T) {
	text, err := remediator.Prompt(remediator.Group{Key: "k", Alerts: []remediator.Alert{{Name: "High 5xx ratio", Service: "web", Environment: "prod"}}})

	require.NoError(t, err)
	require.Contains(t, text, "change_request")
	require.Contains(t, text, "approve_url")
}

func Test_Prompt_PointsAtTheMetricsTheHTTPAlertsUse(t *testing.T) {
	text, err := remediator.Prompt(group("k"))

	require.NoError(t, err)
	require.Contains(t, text, "traefik_service_requests_total")
	require.Contains(t, text, "traefik_service_request_duration_seconds_bucket")
	require.Contains(t, text, "(blue|green)@file")
}

func Test_Prompt_WaitsBeforeJudgingAnAction(t *testing.T) {
	text, err := remediator.Prompt(group("k"))

	require.NoError(t, err)
	require.Contains(t, text, "`kind: time`")
	require.Contains(t, text, "take the second action if you have one left")
	require.Contains(t, text, "A resize is saved in the service's config")
}
