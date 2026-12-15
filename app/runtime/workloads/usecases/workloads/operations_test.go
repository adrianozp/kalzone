package workloads_test

import (
	"context"
	"testing"
	"time"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/runtime/workloads/usecases/fakestore"
	"github.com/adrianozp/kalzone/app/runtime/workloads/usecases/workloads"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/clock"
	"github.com/adrianozp/kalzone/pkg/config"
	"github.com/adrianozp/kalzone/pkg/events"
	"github.com/stretchr/testify/require"
)

type revision struct {
	author      actor.Actor
	slug, env   string
	cpu, memory *int
}

type specs struct {
	byKey   map[string]entities.Spec
	revised []revision
	failure error
}

func (s *specs) CurrentSpec(_ context.Context, slug, env string) (entities.Spec, error) {
	return s.byKey[slug+"/"+env], nil
}

func (s *specs) ReviseResources(_ context.Context, a actor.Actor, slug, env string, cpu, memory *int) error {
	if s.failure != nil {
		return s.failure
	}
	s.revised = append(s.revised, revision{author: a, slug: slug, env: env, cpu: cpu, memory: memory})
	return nil
}

type policy struct {
	gate authz.Gate
	deny error
}

func (p policy) Gate(context.Context, actor.Actor, authz.Action, authz.Resource) (authz.Gate, error) {
	if p.deny != nil {
		return "", p.deny
	}
	if p.gate == "" {
		return authz.Open, nil
	}
	return p.gate, nil
}

type published struct{ events []events.Event }

func (p *published) Publish(_ context.Context, e events.Event) { p.events = append(p.events, e) }

func (p *published) actions() []string {
	result := []string{}
	for _, e := range p.events {
		result = append(result, e.Action)
	}
	return result
}

type authors struct{}

func (authors) LoginOf(_ context.Context, id string) (string, error) { return "login-of-" + id, nil }

func newUsecase(store *fakestore.Store, m *meter, limits config.Workload, s *specs, p policy, pub *published) workloads.WorkloadsUsecase {
	cfg := config.Config{Workload: limits}
	return workloads.NewWorkloadsUsecase(cfg, store, fakestore.Services{}, m, store, store, s, p, pub, authors{})
}

type world struct {
	store *fakestore.Store
	specs *specs
	pub   *published
}

func (w world) usecase(limits config.Workload, gate authz.Gate) workloads.WorkloadsUsecase {
	return newUsecase(w.store, &meter{}, limits, w.specs, policy{gate: gate}, w.pub)
}

func live(store *fakestore.Store, id, serviceID, env string, active bool) {
	store.Deployments[id] = fakestore.Deployment{ServiceID: serviceID, Environment: env, Active: active}
}

func newWorld() world {
	store := fakestore.New()
	live(store, "d1", "s1", "dev", false)
	live(store, "d2", "s2", "dev", false)
	s := &specs{byKey: map[string]entities.Spec{
		"api/dev":    {MemoryMB: 256, CPUMillis: 500},
		"worker/dev": {MemoryMB: 256, CPUMillis: 0},
	}}
	return world{store: store, specs: s, pub: &published{}}
}

func intp(v int) *int { return &v }

func Test_Resize_RefusesMoreThanDouble(t *testing.T) {
	u := newWorld().usecase(config.Workload{}, "")

	_, tooMuch := u.Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{CPUMillis: intp(1001)})
	op, exactlyDouble := u.Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{CPUMillis: intp(1000)})
	_, memoryTooMuch := u.Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{MemoryMB: intp(513)})

	require.ErrorIs(t, tooMuch, apperror.Invalid(""))
	require.NoError(t, exactlyDouble)
	require.Equal(t, entities.OperationPending, op.Status)
	require.ErrorIs(t, memoryTooMuch, apperror.Invalid(""))
}

func Test_Resize_RefusesCPUWhenUnlimited(t *testing.T) {
	u := newWorld().usecase(config.Workload{}, "")

	_, err := u.Resize(ctx, ana, "worker", "dev", workloads.ResizeRequest{CPUMillis: intp(200)})

	require.ErrorIs(t, err, apperror.Invalid(""))
	var appErr *apperror.AppError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, "set cpu_millis with patchConfig first", appErr.Hint)
}

func Test_Resize_RefusesOverMemoryBudget(t *testing.T) {
	u := newWorld().usecase(config.Workload{MemoryBudgetMB: 700}, "")

	_, over := u.Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{MemoryMB: intp(512)})
	_, within := u.Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{MemoryMB: intp(444)})

	require.ErrorIs(t, over, apperror.Invalid(""))
	require.NoError(t, within)
}

func Test_Resize_RefusesOverMaxCPU(t *testing.T) {
	u := newWorld().usecase(config.Workload{MaxCPUMillis: 600}, "")

	_, over := u.Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{CPUMillis: intp(700)})
	_, within := u.Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{CPUMillis: intp(600)})

	require.ErrorIs(t, over, apperror.Invalid(""))
	require.NoError(t, within)
}

func Test_Resize_NothingRequested_Invalid(t *testing.T) {
	_, err := newWorld().usecase(config.Workload{}, "").Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{})

	require.ErrorIs(t, err, apperror.Invalid(""))
}

func Test_Restart_NoLiveDeployment_Conflict(t *testing.T) {
	w := newWorld()
	delete(w.store.Deployments, "d1")

	_, err := w.usecase(config.Workload{}, "").Restart(ctx, ana, "api", "dev")

	var appErr *apperror.AppError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperror.CodeConflict, appErr.Code)
	require.Equal(t, "deploy the service to this environment first", appErr.Hint)
	require.Empty(t, w.store.Operations)
	require.Empty(t, w.pub.events)
}

func Test_Restart_LiveDeploymentIsARemoval_Conflict(t *testing.T) {
	w := newWorld()
	d := w.store.Deployments["d1"]
	d.Removal = true
	w.store.Deployments["d1"] = d

	_, err := w.usecase(config.Workload{}, "").Restart(ctx, ana, "api", "dev")

	require.ErrorIs(t, err, apperror.Conflict(""))
	require.Empty(t, w.store.Operations)
}

func Test_Restart_DeniedCallerLearnsNothingAboutTheService(t *testing.T) {
	w := newWorld()
	u := newUsecase(w.store, &meter{}, config.Workload{}, w.specs, policy{deny: apperror.Forbidden("no")}, w.pub)

	_, err := u.Restart(ctx, outsider, "retired", "dev")

	require.ErrorIs(t, err, apperror.Forbidden(""))
}

func Test_Resize_DeployInProgress_Conflict(t *testing.T) {
	w := newWorld()
	live(w.store, "d3", "s1", "dev", true)

	_, err := w.usecase(config.Workload{}, "").Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{MemoryMB: intp(300)})
	_, restartErr := w.usecase(config.Workload{}, "").Restart(ctx, ana, "api", "dev")

	require.ErrorIs(t, err, apperror.Conflict(""))
	require.ErrorIs(t, restartErr, apperror.Conflict(""))
}

func Test_Resize_NeedsApproval_WithoutBypass(t *testing.T) {
	w := newWorld()

	_, err := w.usecase(config.Workload{}, authz.NeedsApproval).Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{MemoryMB: intp(300)})

	require.Equal(t, apperror.CodeApprovalRequired, apperror.CodeOf(err))
	require.Empty(t, w.store.Operations)
}

func Test_Restart_RecordsTheOperationAndTheTokenInTheAudit(t *testing.T) {
	w := newWorld()
	token := actor.Actor{UserID: "ana", Login: "ana", Services: []string{"s1"}, Token: actor.Token{ID: "k1"}}

	op, err := w.usecase(config.Workload{}, authz.Bypassed).Restart(ctx, token, "api", "dev")

	require.NoError(t, err)
	require.Equal(t, "api-dev", op.Workload)
	require.Equal(t, "k1", w.store.Operations[op.ID].TokenID)
	require.Equal(t, []string{"runtime.restart", "token.bypass_used"}, w.pub.actions())
	require.Equal(t, "k1", w.pub.events[0].TokenID)
}

func Test_Resize_PublishesTheResizeAudit(t *testing.T) {
	w := newWorld()

	_, err := w.usecase(config.Workload{}, "").Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{MemoryMB: intp(300)})

	require.NoError(t, err)
	require.Equal(t, []string{"runtime.resize"}, w.pub.actions())
}

func pendingResize(t *testing.T, w world) entities.Operation {
	t.Helper()
	op, err := w.usecase(config.Workload{}, "").Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{CPUMillis: intp(900), MemoryMB: intp(300)})
	require.NoError(t, err)
	return op
}

func claim(t *testing.T, w world, agent string) entities.Operation {
	t.Helper()
	op, claimed, err := w.usecase(config.Workload{}, "").ClaimOperation(ctx, agent)
	require.NoError(t, err)
	require.True(t, claimed)
	return op
}

func claimedResize(t *testing.T, w world) entities.Operation {
	t.Helper()
	pendingResize(t, w)
	return claim(t, w, "host-1")
}

func Test_ClaimOperation_HandsOutTheOldestPendingOnceToOneAgent(t *testing.T) {
	w := newWorld()
	pendingResize(t, w)

	first := claim(t, w, "host-1")
	_, again, err := w.usecase(config.Workload{}, "").ClaimOperation(ctx, "host-2")

	require.NoError(t, err)
	require.False(t, again)
	require.Equal(t, entities.OperationInProgress, w.store.Operations[first.ID].Status)
	require.Equal(t, "host-1", w.store.Operations[first.ID].Agent)
}

func Test_ClaimOperation_NothingPending_ReportsNone(t *testing.T) {
	_, claimed, err := newWorld().usecase(config.Workload{}, "").ClaimOperation(ctx, "host-1")

	require.NoError(t, err)
	require.False(t, claimed)
}

func Test_FinishOperation_NotClaimedYet_Conflict(t *testing.T) {
	w := newWorld()
	op := pendingResize(t, w)

	err := w.usecase(config.Workload{}, "").FinishOperation(ctx, "host-1", op.ID, "")

	require.ErrorIs(t, err, apperror.Conflict(""))
	require.Empty(t, w.specs.revised)
	require.Equal(t, entities.OperationPending, w.store.Operations[op.ID].Status)
}

func Test_FinishOperation_ClaimedByAnotherAgent_Forbidden(t *testing.T) {
	w := newWorld()
	op := claimedResize(t, w)

	err := w.usecase(config.Workload{}, "").FinishOperation(ctx, "host-2", op.ID, "")

	require.ErrorIs(t, err, apperror.Forbidden(""))
	require.Empty(t, w.specs.revised)
	require.Equal(t, entities.OperationInProgress, w.store.Operations[op.ID].Status)
}

func Test_FinishOperation_ResizeSuccess_WritesRevision(t *testing.T) {
	w := newWorld()
	op := claimedResize(t, w)
	deployments := len(w.store.Deployments)

	err := w.usecase(config.Workload{}, "").FinishOperation(ctx, "host-1", op.ID, "")

	require.NoError(t, err)
	require.Len(t, w.specs.revised, 1)
	got := w.specs.revised[0]
	require.Equal(t, "login-of-ana", got.author.Login)
	require.Equal(t, "api", got.slug)
	require.Equal(t, 900, *got.cpu)
	require.Equal(t, 300, *got.memory)
	require.Len(t, w.store.Deployments, deployments)
	require.Equal(t, entities.OperationSucceeded, w.store.Operations[op.ID].Status)
	require.Equal(t, "host-1", w.store.Operations[op.ID].Agent)
}

func Test_FinishOperation_ResizeFailure_WritesNoRevision(t *testing.T) {
	w := newWorld()
	op := claimedResize(t, w)

	err := w.usecase(config.Workload{}, "").FinishOperation(ctx, "host-1", op.ID, "docker update failed")

	require.NoError(t, err)
	require.Empty(t, w.specs.revised)
	require.Equal(t, entities.OperationFailed, w.store.Operations[op.ID].Status)
	require.Equal(t, "docker update failed", w.store.Operations[op.ID].Error)
}

func Test_FinishOperation_RestartSuccess_WritesNoRevision(t *testing.T) {
	w := newWorld()
	op, err := w.usecase(config.Workload{}, "").Restart(ctx, ana, "api", "dev")
	require.NoError(t, err)
	claim(t, w, "host-1")

	require.NoError(t, w.usecase(config.Workload{}, "").FinishOperation(ctx, "host-1", op.ID, ""))

	require.Empty(t, w.specs.revised)
}

func Test_FinishOperation_AlreadyFinished_Conflict(t *testing.T) {
	w := newWorld()
	op := claimedResize(t, w)
	require.NoError(t, w.usecase(config.Workload{}, "").FinishOperation(ctx, "host-1", op.ID, ""))

	err := w.usecase(config.Workload{}, "").FinishOperation(ctx, "host-1", op.ID, "")

	require.ErrorIs(t, err, apperror.Conflict(""))
	require.Len(t, w.specs.revised, 1)
}

func Test_Operation_HidesOtherServicesOperations(t *testing.T) {
	w := newWorld()
	op := pendingResize(t, w)

	_, seen := w.usecase(config.Workload{}, "").Operation(ctx, ana, op.ID)
	_, hidden := w.usecase(config.Workload{}, "").Operation(ctx, outsider, op.ID)

	require.NoError(t, seen)
	require.ErrorIs(t, hidden, apperror.NotFound(""))
}

func Test_ExpireOperations_FailsAfter5Minutes(t *testing.T) {
	w := newWorld()
	start := time.Now()
	clock.WithTime(start)
	t.Cleanup(func() { clock.Clock = nil })
	op := pendingResize(t, w)

	clock.WithTime(start.Add(4 * time.Minute))
	early, _ := w.usecase(config.Workload{}, "").Sweep(ctx)
	clock.WithTime(start.Add(6 * time.Minute))
	late, err := w.usecase(config.Workload{}, "").Sweep(ctx)

	require.NoError(t, err)
	require.Equal(t, 0, early)
	require.Equal(t, 1, late)
	require.Equal(t, entities.OperationFailed, w.store.Operations[op.ID].Status)
	require.NotNil(t, w.store.Operations[op.ID].FinishedAt)
}

func Test_ExpireOperations_FailsSilentInProgressAfter10Minutes(t *testing.T) {
	w := newWorld()
	start := time.Now()
	clock.WithTime(start)
	t.Cleanup(func() { clock.Clock = nil })
	op := claimedResize(t, w)

	clock.WithTime(start.Add(9 * time.Minute))
	early, _ := w.usecase(config.Workload{}, "").Sweep(ctx)
	clock.WithTime(start.Add(11 * time.Minute))
	late, err := w.usecase(config.Workload{}, "").Sweep(ctx)

	require.NoError(t, err)
	require.Equal(t, 0, early)
	require.Equal(t, 1, late)
	require.Equal(t, entities.OperationFailed, w.store.Operations[op.ID].Status)
	require.Equal(t, "the agent did not report back", w.store.Operations[op.ID].Error)
	require.NotNil(t, w.store.Operations[op.ID].FinishedAt)
}

func Test_FinishOperation_ReviseFails_OperationStaysRetryable(t *testing.T) {
	w := newWorld()
	op := claimedResize(t, w)
	w.specs.failure = apperror.Conflict("config busy")

	err := w.usecase(config.Workload{}, "").FinishOperation(ctx, "host-1", op.ID, "")

	require.ErrorIs(t, err, apperror.Conflict(""))
	require.Equal(t, entities.OperationInProgress, w.store.Operations[op.ID].Status)
	w.specs.failure = nil
	require.NoError(t, w.usecase(config.Workload{}, "").FinishOperation(ctx, "host-1", op.ID, ""))
	require.Equal(t, entities.OperationSucceeded, w.store.Operations[op.ID].Status)
}

func Test_Resize_CountsPendingResizesAgainstTheBudget(t *testing.T) {
	w := newWorld()
	w.specs.byKey["api/dev"] = entities.Spec{MemoryMB: 1500, CPUMillis: 500}
	w.specs.byKey["worker/dev"] = entities.Spec{MemoryMB: 1500}
	u := w.usecase(config.Workload{MemoryBudgetMB: 3500}, "")

	_, first := u.Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{MemoryMB: intp(1900)})
	_, second := u.Resize(ctx, ana, "worker", "dev", workloads.ResizeRequest{MemoryMB: intp(1900)})

	require.NoError(t, first)
	require.ErrorIs(t, second, apperror.Invalid(""))
}

func Test_Resize_ReplacingItsOwnPendingResizeIsNotDoubleCounted(t *testing.T) {
	w := newWorld()
	w.specs.byKey["api/dev"] = entities.Spec{MemoryMB: 1500, CPUMillis: 500}
	w.specs.byKey["worker/dev"] = entities.Spec{MemoryMB: 1500}
	u := w.usecase(config.Workload{MemoryBudgetMB: 3500}, "")
	_, first := u.Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{MemoryMB: intp(1900)})

	_, again := u.Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{MemoryMB: intp(2000)})

	require.NoError(t, first)
	require.NoError(t, again)
}

func Test_Resize_ShrinkAndCPUOnlyWorkWhenAlreadyOverBudget(t *testing.T) {
	u := newWorld().usecase(config.Workload{MemoryBudgetMB: 100}, "")

	_, shrink := u.Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{MemoryMB: intp(200)})
	_, cpuOnly := u.Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{CPUMillis: intp(600)})
	_, grow := u.Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{MemoryMB: intp(300)})

	require.NoError(t, shrink)
	require.NoError(t, cpuOnly)
	require.ErrorIs(t, grow, apperror.Invalid(""))
}

func Test_Resize_LeavesOutTheMemoryOfARemovedWorkload(t *testing.T) {
	w := newWorld()
	w.specs.byKey["api/dev"] = entities.Spec{MemoryMB: 600, CPUMillis: 500}
	w.specs.byKey["worker/dev"] = entities.Spec{MemoryMB: 1500}
	removed := w.store.Deployments["d2"]
	removed.Removal = true
	w.store.Deployments["d2"] = removed

	_, err := w.usecase(config.Workload{MemoryBudgetMB: 1024}, "").Resize(ctx, ana, "api", "dev", workloads.ResizeRequest{MemoryMB: intp(900)})

	require.NoError(t, err)
}
