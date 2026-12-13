package web_test

import (
	"testing"

	"github.com/klzn-labs/kalzone/app/web"
	"github.com/klzn-labs/kalzone/pkg/actor"
	"github.com/stretchr/testify/require"
)

type grafana bool

func (g grafana) Enabled() bool { return bool(g) }

var (
	admin  = actor.Actor{UserID: "u1", Admin: true}
	person = actor.Actor{UserID: "u2", Services: []string{"s1"}}
)

func Test_AdminCharts_EmbedFourPanelsOfTheMainOrgAndLinkTheDashboard(t *testing.T) {
	c := web.QueueCharts(grafana(true), admin, "q-1")

	require.True(t, c.Enabled)
	require.Len(t, c.Panels, 4)
	require.Equal(t, "/grafana/d-solo/kalzone-queue?from=now-6h&orgId=1&panelId=1&theme=light&to=now&var-queue_id=q-1", c.Panels[0].Light)
	require.Equal(t, "/grafana/d/kalzone-queue?orgId=1&var-queue_id=q-1", c.Dashboard)
	require.Equal(t, 2, c.Columns)
}

func Test_DatabaseCharts_PutThreeChartsInARowAndTheSlowQueriesUnderThem(t *testing.T) {
	c := web.DatabaseCharts(grafana(true), admin, "s", "u")

	require.Equal(t, 3, c.Columns)
	require.Equal(t, []bool{false, false, false, true}, []bool{c.Panels[0].Wide, c.Panels[1].Wide, c.Panels[2].Wide, c.Panels[3].Wide})
	require.Contains(t, c.Panels[3].Light, "panelId=4")
}

func Test_AdminCharts_AreOffWithoutGrafanaOrForSomeoneWhoIsNotAnAdmin(t *testing.T) {
	off := web.DatabaseCharts(grafana(false), admin, "s", "u")
	notAdmin := web.DatabaseCharts(grafana(true), person, "s", "u")

	require.False(t, off.Enabled)
	require.False(t, notAdmin.Enabled)
}
