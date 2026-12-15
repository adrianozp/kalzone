package agents

import (
	"context"
	"time"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
)

func (u AgentsUsecase) ReportStatus(ctx context.Context, agent string, at time.Time, snapshots []workloads.Snapshot) error {
	statuses := make([]workloads.RuntimeStatus, 0, len(snapshots))
	for _, snapshot := range snapshots {
		service, err := u.services.FindService(ctx, snapshot.Service)
		if apperror.CodeOf(err) == apperror.CodeNotFound {
			continue
		}
		if err != nil {
			return err
		}
		statuses = append(statuses, stamped(snapshot, service.ID, agent, at))
	}
	return u.store.SaveRuntime(ctx, statuses)
}

func stamped(snapshot workloads.Snapshot, serviceID, agent string, at time.Time) workloads.RuntimeStatus {
	status := snapshot.Status
	status.ServiceID, status.Environment, status.Agent, status.ObservedAt = serviceID, snapshot.Environment, agent, at
	status.HealthLog = workloads.ClipHealthLog(status.HealthLog)
	return status
}
