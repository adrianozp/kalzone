package incidents

import (
	"context"

	"github.com/adrianozp/kalzone/app/runtime/incident/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
)

type Outcome struct {
	Status  entities.Status
	Report  string
	Actions []string
}

var (
	errStatus = apperror.Invalid("status must be fixed, escalated or failed").WithField("status").
			WithHint("send {\"status\": \"fixed\", \"report\": \"...\", \"actions\": [...]}")
	errReportSize = apperror.Invalid("report is larger than 16 KiB").WithField("report").
			WithHint("shorten the report to at most 16384 bytes")
	errActionCount = apperror.Invalid("actions has more than 20 items").WithField("actions").
			WithHint("send at most 20 short actions")
	errActionLength = apperror.Invalid("an action is longer than 500 characters").WithField("actions").
			WithHint("keep each action to one short sentence")
	errAlreadyFinished = apperror.Conflict("the incident is already finished").
				WithHint("start a new incident with POST /api/v1/incidents")
)

func (u IncidentsUsecase) Finish(ctx context.Context, a actor.Actor, id string, o Outcome) (entities.Incident, error) {
	i, err := u.GetFor(ctx, a, id)
	if err != nil {
		return entities.Incident{}, err
	}
	if err := u.allowed(ctx, a, i.ServiceID, i.Environment); err != nil {
		return entities.Incident{}, err
	}
	if err := checkOutcome(i, o); err != nil {
		return entities.Incident{}, err
	}
	ended := now()
	i.Status, i.Report, i.Actions, i.EndedAt = o.Status, o.Report, append([]string{}, o.Actions...), &ended
	if err := u.store.Finish(ctx, i); err != nil {
		return entities.Incident{}, err
	}
	u.publish(ctx, a, "incident.finished", i)
	return i, nil
}

func checkOutcome(i entities.Incident, o Outcome) error {
	if i.Status.Final() {
		return errAlreadyFinished
	}
	if !o.Status.Final() {
		return errStatus
	}
	if len(o.Report) > entities.MaxReportBytes {
		return errReportSize
	}
	return checkActions(o.Actions)
}

func checkActions(actions []string) error {
	if len(actions) > entities.MaxActions {
		return errActionCount
	}
	for _, action := range actions {
		if len([]rune(action)) > entities.MaxActionLength {
			return errActionLength
		}
	}
	return nil
}
