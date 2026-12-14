package remediator_test

import (
	"os"
	"testing"
	"time"

	"github.com/adrianozp/kalzone/internal/remediator"
	"github.com/stretchr/testify/require"
)

func firingPayload(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/grafana-firing.json")
	require.NoError(t, err)
	return body
}

func Test_ParseGrafana_KeepsTheFiringAlertsOfTheGroup(t *testing.T) {
	group, firing, err := remediator.ParseGrafana(firingPayload(t))

	require.NoError(t, err)
	require.True(t, firing)
	require.Equal(t, `{}/{app=~"otel-.*"}:{grafana_folder="Kalzone"}`, group.Key)
	require.Len(t, group.Alerts, 2)
	require.Equal(t, "High p95 latency", group.Alerts[0].Name)
	require.Equal(t, "otel-frontend-proxy-prod p95 above 1s", group.Alerts[0].Summary)
	require.Equal(t, time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC), group.Alerts[0].StartsAt)
}

func Test_ParseGrafana_NamesTheServiceFromTheRouteOrTheContainer(t *testing.T) {
	group, _, err := remediator.ParseGrafana(firingPayload(t))

	require.NoError(t, err)
	require.Equal(t, "otel-frontend-proxy", group.Alerts[0].Service)
	require.Equal(t, "prod", group.Alerts[0].Environment)
	require.Equal(t, "otel-astronomy-db", group.Alerts[1].Service)
	require.Equal(t, "prod", group.Alerts[1].Environment)
}

func Test_ParseGrafana_IgnoresAResolvedGroup(t *testing.T) {
	body := []byte(`{"status":"resolved","groupKey":"k","alerts":[{"status":"resolved","labels":{"alertname":"x","app":"a-prod"}}]}`)

	_, firing, err := remediator.ParseGrafana(body)

	require.NoError(t, err)
	require.False(t, firing)
}

func Test_ParseGrafana_KeysAGroupWithoutAKeyByItsFirstAlert(t *testing.T) {
	body := []byte(`{"status":"firing","alerts":[{"status":"firing","labels":{"alertname":"Down","app":"shop-dev"}}]}`)

	group, _, err := remediator.ParseGrafana(body)

	require.NoError(t, err)
	require.Equal(t, "Down/shop/dev", group.Key)
}

func Test_ParseGrafana_RefusesABodyThatIsNotJSON(t *testing.T) {
	_, _, err := remediator.ParseGrafana([]byte("not json"))

	require.ErrorContains(t, err, "alert payload")
}
