package web

import (
	"net/url"
	"strconv"

	observe "github.com/adrianozp/kalzone/app/runtime/observe/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
)

type Grafana interface {
	Enabled() bool
}

type Charts struct {
	Enabled   bool
	Columns   int
	Panels    []ChartPanel
	Dashboard string
}

type ChartPanel struct {
	Title string
	Wide  bool
	Light string
	Dark  string
}

func AdminCharts(grafana Grafana, a actor.Actor, uid string, embeds []observe.EmbeddedPanel, vars url.Values) Charts {
	if !grafana.Enabled() || !a.Admin {
		return Charts{}
	}
	vars.Set("orgId", strconv.Itoa(observe.MainOrg))
	panels := make([]ChartPanel, 0, len(embeds))
	for _, e := range embeds {
		panel := chartPanel(uid, e.ID, vars)
		panel.Wide = e.Wide
		panels = append(panels, panel)
	}
	return Charts{Enabled: true, Columns: columnsFor(embeds), Panels: panels, Dashboard: "/grafana/d/" + uid + "?" + vars.Encode()}
}

func columnsFor(embeds []observe.EmbeddedPanel) int {
	narrow := 0
	for _, e := range embeds {
		if !e.Wide {
			narrow++
		}
	}
	if narrow == 3 {
		return 3
	}
	return 2
}

func chartPanel(uid string, id int, vars url.Values) ChartPanel {
	src := func(theme string) string {
		q := url.Values{"panelId": {strconv.Itoa(id)}, "from": {"now-6h"}, "to": {"now"}, "theme": {theme}}
		for name, values := range vars {
			q[name] = values
		}
		return "/grafana/d-solo/" + uid + "?" + q.Encode()
	}
	return ChartPanel{Title: "panel " + strconv.Itoa(id), Light: src("light"), Dark: src("dark")}
}

func DatabaseCharts(grafana Grafana, a actor.Actor, schema, user string) Charts {
	return AdminCharts(grafana, a, observe.DatabaseDashboardUID, observe.DatabaseEmbeds, url.Values{"var-schema": {schema}, "var-user": {user}})
}

func QueueCharts(grafana Grafana, a actor.Actor, queueID string) Charts {
	return AdminCharts(grafana, a, observe.QueueDashboardUID, observe.QueueEmbeds, url.Values{"var-queue_id": {queueID}})
}
