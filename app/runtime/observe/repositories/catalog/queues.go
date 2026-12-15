package catalog

import (
	"context"

	queue "github.com/adrianozp/kalzone/app/resources/queue/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
)

type QueueLister interface {
	ListFor(ctx context.Context, a actor.Actor, environment string) ([]queue.Queue, error)
}

type Queues struct {
	queues QueueLister
}

func NewQueues(queues QueueLister) Queues {
	return Queues{queues: queues}
}

func (q Queues) VisibleQueueIDs(ctx context.Context, a actor.Actor) ([]string, error) {
	list, err := q.queues.ListFor(ctx, a, "")
	ids := make([]string, 0, len(list))
	for _, item := range list {
		ids = append(ids, item.ID)
	}
	return ids, err
}
