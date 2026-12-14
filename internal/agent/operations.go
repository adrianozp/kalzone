package agent

import (
	"context"
	"log"

	"github.com/adrianozp/kalzone/pkg/agentapi"
)

func (a Agent) operateOnce(ctx context.Context) bool {
	op, claimed, err := a.plane.ClaimOperation(ctx)
	if err != nil {
		log.Printf("claim operation: %v", err)
		return false
	}
	if !claimed {
		return false
	}
	log.Printf("%s %s (%s)", op.Kind, op.Workload, op.ID)
	a.finishOperation(ctx, op, a.runtime.Run(ctx, op))
	return true
}

func (a Agent) finishOperation(ctx context.Context, op agentapi.Operation, runErr error) {
	failure := ""
	if runErr != nil {
		failure = runErr.Error()
	}
	if err := a.plane.FinishOperation(context.WithoutCancel(ctx), op.ID, failure); err != nil {
		log.Printf("finish operation %s: %v", op.ID, err)
	}
}
