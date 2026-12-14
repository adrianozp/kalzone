package remediator_test

import (
	"context"
	"testing"
	"time"

	"github.com/adrianozp/kalzone/internal/remediator"
	"github.com/stretchr/testify/require"
)

type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func group(key string) remediator.Group {
	return remediator.Group{Key: key, Alerts: []remediator.Alert{{Name: "Down", Service: "shop", Environment: "prod"}}}
}

func handleOne(t *testing.T, q *remediator.Queue) string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	var handled string
	q.Work(ctx, func(_ context.Context, g remediator.Group) {
		handled = g.Key
		cancel()
	})
	return handled
}

func Test_Queue_RefusesAGroupAlreadyQueued(t *testing.T) {
	q := remediator.NewQueue(4, 30*time.Minute, time.Now)

	require.True(t, q.Offer(group("a")))
	require.False(t, q.Offer(group("a")))
	require.True(t, q.Offer(group("b")))
}

func Test_Queue_RefusesAGroupFinishedLessThanTheQuietPeriodAgo(t *testing.T) {
	c := &clock{at: time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)}
	q := remediator.NewQueue(4, 30*time.Minute, c.now)
	q.Offer(group("a"))
	require.Equal(t, "a", handleOne(t, q))

	c.at = c.at.Add(29 * time.Minute)
	require.False(t, q.Offer(group("a")))
	c.at = c.at.Add(time.Minute)
	require.True(t, q.Offer(group("a")))
}

func Test_Queue_RefusesWhenFull(t *testing.T) {
	q := remediator.NewQueue(1, 30*time.Minute, time.Now)

	require.True(t, q.Offer(group("a")))
	require.False(t, q.Offer(group("b")))
}

func Test_Queue_HandlesGroupsInArrivalOrder(t *testing.T) {
	q := remediator.NewQueue(4, 30*time.Minute, time.Now)
	q.Offer(group("first"))
	q.Offer(group("second"))

	require.Equal(t, "first", handleOne(t, q))
	require.Equal(t, "second", handleOne(t, q))
}
