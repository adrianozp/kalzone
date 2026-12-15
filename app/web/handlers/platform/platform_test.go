package platform_test

import (
	"testing"
	"time"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/web/handlers/platform"
	"github.com/stretchr/testify/require"
)

func Test_GraphURLOpensTheDashboardOnTenMinutesAroundTheDeploy(t *testing.T) {
	at := time.Date(2026, 10, 21, 16, 9, 31, 0, time.UTC)

	got := platform.GraphURL("controlplane", workloads.PlatformDeploy{At: at})

	require.Equal(t, "/grafana/d/kalzone-controlplane?time=1792598971000&time.window=600000", got)
}
