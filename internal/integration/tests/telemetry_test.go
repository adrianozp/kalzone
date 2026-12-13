package tests

import (
	"net/http"
	"testing"

	"github.com/klzn-labs/kalzone/internal/integration"
	"github.com/stretchr/testify/require"
)

const lokiRange = "/telemetry/all/loki/loki/api/v1/query_range?query=%7Bservice%3D~%22.%2B%22%7D"

func telemetryAuth(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

func Test_TheAllLokiDatasourceReadsEveryServiceAndThePlatformTenants(t *testing.T) {
	s, _ := setupPlaces(t)

	answer := s.Raw(t, http.MethodGet, lokiRange, nil, telemetryAuth(integration.TelemetryAll))

	require.Equal(t, http.StatusOK, answer.Status, answer.Body)
	received := s.Telemetry.Received()
	require.Len(t, received, 1)
	require.Equal(t, "/loki-root/loki/api/v1/query_range", received[0].Path)
	require.Equal(t, `{service=~".+"}`, received[0].Form.Get("query"))
	require.Equal(t, "places-api-dev|places-api-prod|controlplane|platform|fake", received[0].Tenants)
}

func Test_TelemetryRefusesAWrongTokenWritesAndPrometheus(t *testing.T) {
	s, _ := setupPlaces(t)

	wrong := s.Raw(t, http.MethodGet, lokiRange, nil, telemetryAuth("nope"))
	anonymous := s.Raw(t, http.MethodGet, lokiRange, nil, nil)
	push := s.Raw(t, http.MethodPost, "/telemetry/all/loki/loki/api/v1/push", []byte("{}"), telemetryAuth(integration.TelemetryAll))
	prometheus := s.Raw(t, http.MethodGet, "/telemetry/all/prometheus/api/v1/query?query=up", nil, telemetryAuth(integration.TelemetryAll))

	require.Equal(t, http.StatusUnauthorized, wrong.Status, wrong.Body)
	require.Equal(t, http.StatusUnauthorized, anonymous.Status, anonymous.Body)
	require.Equal(t, http.StatusForbidden, push.Status, push.Body)
	require.Equal(t, http.StatusNotFound, prometheus.Status, prometheus.Body)
	require.Empty(t, s.Telemetry.Received())
}
