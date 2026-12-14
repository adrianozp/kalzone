package remediator_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/adrianozp/kalzone/internal/remediator"
	"github.com/stretchr/testify/require"
)

var now = time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

type platform struct {
	incidents []remediator.Incident
	opened    []remediator.Alert
	finished  map[string]string
	whoamiErr error
}

func (p *platform) TokenID(context.Context) (string, error) { return "tok-remediator", p.whoamiErr }

func (p *platform) Incidents(_ context.Context, q url.Values) ([]remediator.Incident, error) {
	var out []remediator.Incident
	for _, i := range p.incidents {
		if q.Get("status") == "" || q.Get("status") == i.Status {
			out = append(out, i)
		}
	}
	return out, nil
}

func (p *platform) Open(_ context.Context, a remediator.Alert) (remediator.Incident, error) {
	p.opened = append(p.opened, a)
	return remediator.Incident{ID: "opened", Service: a.Service, Environment: a.Environment, Alert: a.Name, Status: "investigating"}, nil
}

func (p *platform) Finish(_ context.Context, id, status, report string) (remediator.Incident, error) {
	if p.finished == nil {
		p.finished = map[string]string{}
	}
	p.finished[id] = report
	return remediator.Incident{ID: id, Alert: "Down", Service: "shop", Environment: "prod", Status: status, Report: report}, nil
}

type agent struct{ outcome remediator.Outcome }

func (a agent) Run(context.Context, remediator.Group) remediator.Outcome { return a.outcome }

type notes struct {
	sent []string
	err  error
}

func (n *notes) Send(text string) error {
	n.sent = append(n.sent, text)
	return n.err
}

func incident(id, token, status string, started time.Time) remediator.Incident {
	return remediator.Incident{ID: id, Service: "shop", Environment: "prod", Alert: "Down", Status: status, Report: "cpu starved", TokenID: token, StartedAt: started}
}

func Test_Recover_FailsOnlyTheRemediatorsOpenIncidents(t *testing.T) {
	p := &platform{incidents: []remediator.Incident{
		incident("mine", "tok-remediator", "investigating", now.Add(-time.Hour)),
		incident("theirs", "tok-other", "investigating", now.Add(-time.Hour)),
		incident("done", "tok-remediator", "fixed", now.Add(-time.Hour)),
	}}
	app := remediator.NewApp(agent{}, p, &notes{}, func() time.Time { return now })

	require.NoError(t, app.Recover(context.Background()))

	require.Len(t, p.finished, 1)
	require.Contains(t, p.finished["mine"], "restarted")
}

func Test_Recover_ReportsAPlatformItCannotReach(t *testing.T) {
	p := &platform{whoamiErr: errors.New("connection refused")}
	app := remediator.NewApp(agent{}, p, &notes{}, func() time.Time { return now })

	require.ErrorContains(t, app.Recover(context.Background()), "connection refused")
}

func Test_Handle_ReportsTheIncidentTheAgentFinished(t *testing.T) {
	p := &platform{incidents: []remediator.Incident{
		incident("run", "tok-remediator", "fixed", now),
		incident("earlier", "tok-remediator", "escalated", now.Add(-time.Hour)),
	}}
	n := &notes{}
	app := remediator.NewApp(agent{remediator.Outcome{Status: remediator.Finished, Text: "fixed"}}, p, n, func() time.Time { return now })

	app.Handle(context.Background(), group("g"))

	require.Empty(t, p.finished)
	require.Equal(t, []string{"**Remediation fixed**: Down on shop (prod)\nincident run\ncpu starved"}, n.sent)
}

func Test_Handle_FailsAnIncidentTheAgentLeftOpen(t *testing.T) {
	p := &platform{incidents: []remediator.Incident{incident("run", "tok-remediator", "investigating", now)}}
	n := &notes{}
	app := remediator.NewApp(agent{remediator.Outcome{Status: remediator.Failed, Text: "the run timed out"}}, p, n, func() time.Time { return now })

	app.Handle(context.Background(), group("g"))

	require.Contains(t, p.finished["run"], "still open")
	require.Contains(t, p.finished["run"], "the run timed out")
	require.True(t, strings.HasPrefix(n.sent[0], "**Remediation failed**: Down on shop (prod)"))
}

func Test_Handle_RecordsAFailedIncidentWhenTheAgentOpenedNone(t *testing.T) {
	p := &platform{}
	n := &notes{}
	app := remediator.NewApp(agent{remediator.Outcome{Status: remediator.Failed, Text: "the agent stopped (error_max_turns)"}}, p, n, func() time.Time { return now })

	app.Handle(context.Background(), group("g"))

	require.Equal(t, "shop", p.opened[0].Service)
	require.Contains(t, p.finished["opened"], "opened no incident")
	require.Len(t, n.sent, 1)
}

func Test_Handle_SaysTheAgentIsUnavailable(t *testing.T) {
	p := &platform{}
	n := &notes{err: errors.New("discord down")}
	outcome := remediator.Outcome{Status: remediator.Unavailable, Text: "Not logged in · Please run /login"}
	app := remediator.NewApp(agent{outcome}, p, n, func() time.Time { return now })

	app.Handle(context.Background(), group("g"))

	require.Equal(t, []string{"**Remediation agent unavailable**\nDown on shop (prod): \nNot logged in · Please run /login"}, n.sent)
	require.Contains(t, p.finished["opened"], "Not logged in")
}
