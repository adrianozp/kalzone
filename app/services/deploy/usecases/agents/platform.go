package agents

import (
	"context"
	"time"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
)

const (
	platformHistory = 20
	reasonLength    = 500
)

var errUnknownComponent = apperror.NotFound("unknown platform component")

func (u AgentsUsecase) ReportPlatform(ctx context.Context, agent string, at time.Time, c workloads.PlatformComponent) error {
	if !workloads.IsPlatformComponent(c.Name) {
		return errUnknownComponent
	}
	c.Agent, c.ObservedAt = agent, at
	c.History = clippedHistory(c.History)
	return u.store.SavePlatform(ctx, c)
}

func clippedHistory(history []workloads.PlatformDeploy) []workloads.PlatformDeploy {
	kept := make([]workloads.PlatformDeploy, 0, min(len(history), platformHistory))
	for _, d := range history[:min(len(history), platformHistory)] {
		d.Reason = clipRunes(d.Reason, reasonLength)
		kept = append(kept, d)
	}
	return kept
}

func clipRunes(s string, limit int) string {
	runes := []rune(s)
	return string(runes[:min(len(runes), limit)])
}
