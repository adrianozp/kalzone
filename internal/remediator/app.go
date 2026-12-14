package remediator

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/adrianozp/kalzone/internal/discord"
)

const (
	queueSize   = 32
	quietPeriod = 30 * time.Minute
	clockSkew   = 5 * time.Second
	restarted   = "The remediator restarted while this incident was open, so its run ended without a report."
)

type Agent interface {
	Run(ctx context.Context, g Group) Outcome
}

type Platform interface {
	TokenID(ctx context.Context) (string, error)
	Incidents(ctx context.Context, query url.Values) ([]Incident, error)
	Open(ctx context.Context, a Alert) (Incident, error)
	Finish(ctx context.Context, id, status, report string) (Incident, error)
}

type Notifier interface {
	Send(text string) error
}

type App struct {
	agent    Agent
	platform Platform
	notifier Notifier
	now      func() time.Time
	tokenID  string
}

func NewApp(agent Agent, platform Platform, notifier Notifier, now func() time.Time) *App {
	return &App{agent: agent, platform: platform, notifier: notifier, now: now}
}

func Build(cfg Config) (*App, *Queue, http.Handler) {
	app := NewApp(NewRunner(cfg.Run, cfg.KalzoneURL, cfg.Token), NewKalzone(cfg.KalzoneURL, cfg.Token), discord.New(cfg.DiscordURL), time.Now)
	queue := NewQueue(queueSize, quietPeriod, time.Now)
	mux := http.NewServeMux()
	mux.Handle("POST /alerts", NewWebhook(cfg.Secret, queue))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	return app, queue, mux
}

func (a *App) Recover(ctx context.Context) error {
	open, err := a.own(ctx, url.Values{"status": {"investigating"}, "limit": {"100"}}, time.Time{})
	if err != nil {
		return err
	}
	for _, i := range open {
		a.close(ctx, i, restarted)
	}
	return nil
}

func (a *App) Handle(ctx context.Context, g Group) {
	started := a.now().Add(-clockSkew)
	outcome := a.agent.Run(ctx, g)
	log.Printf("alert group %s: the agent %s", g.Key, outcome.Status)
	incidents := a.settle(context.WithoutCancel(ctx), g, outcome, started)
	for _, text := range Messages(g, outcome, incidents) {
		if err := a.notifier.Send(text); err != nil {
			log.Printf("discord report of %s not sent: %v", g.Key, err)
		}
	}
}

func (a *App) settle(ctx context.Context, g Group, o Outcome, since time.Time) []Incident {
	found, err := a.own(ctx, url.Values{"limit": {"20"}}, since)
	if err != nil {
		log.Printf("incidents of %s: %v", g.Key, err)
		return nil
	}
	if len(found) == 0 {
		return a.record(ctx, g, o)
	}
	for n, i := range found {
		found[n] = a.close(ctx, i, "The run ended with this incident still open.\n\n"+o.Text)
	}
	return found
}

func (a *App) record(ctx context.Context, g Group, o Outcome) []Incident {
	opened, err := a.platform.Open(ctx, g.Alerts[0])
	if err != nil {
		log.Printf("incident for %s not recorded: %v", g.Key, err)
		return nil
	}
	return []Incident{a.close(ctx, opened, "The agent opened no incident ("+o.Status+").\n\n"+o.Text)}
}

func (a *App) close(ctx context.Context, i Incident, report string) Incident {
	if i.Status != "investigating" {
		return i
	}
	closed, err := a.platform.Finish(ctx, i.ID, Failed, report)
	if err != nil {
		log.Printf("incident %s left open: %v", i.ID, err)
		return i
	}
	return closed
}

func (a *App) own(ctx context.Context, query url.Values, since time.Time) ([]Incident, error) {
	me, err := a.me(ctx)
	if err != nil {
		return nil, err
	}
	all, err := a.platform.Incidents(ctx, query)
	var mine []Incident
	for _, i := range all {
		if i.TokenID == me && !i.StartedAt.Before(since) {
			mine = append(mine, i)
		}
	}
	return mine, err
}

func (a *App) me(ctx context.Context) (string, error) {
	if a.tokenID != "" {
		return a.tokenID, nil
	}
	id, err := a.platform.TokenID(ctx)
	a.tokenID = id
	return id, err
}
