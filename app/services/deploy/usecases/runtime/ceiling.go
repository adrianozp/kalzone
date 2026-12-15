package runtime

import (
	"context"
	"fmt"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/services/deploy/entities"
	envconfig "github.com/adrianozp/kalzone/app/services/envconfig/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
)

type Budget struct {
	UsedMemoryMB int
}

type Ceiling struct {
	MemoryBudgetMB int
	MaxCPUMillis   int
}

var errCPUUnlimited = apperror.Invalid("this workload has no CPU limit to grow").WithField("cpu_millis").
	WithHint("set cpu_millis with patchConfig first")

func checkCeiling(current, requested entities.RuntimeSpec, used Budget, limits Ceiling) error {
	if err := checkCPU(current.CPUMillis, requested.CPUMillis, limits.MaxCPUMillis); err != nil {
		return err
	}
	return checkMemory(current.MemoryMB, requested.MemoryMB, used, limits.MemoryBudgetMB)
}

func checkCPU(current, requested, max int) error {
	if requested == current {
		return nil
	}
	if current == 0 {
		return errCPUUnlimited
	}
	return firstError(withinRange("cpu_millis", requested, envconfig.MinCPUMillis, envconfig.MaxCPUMillis), atMostDouble("cpu_millis", current, requested), underMaxCPU(requested, max))
}

func checkMemory(current, requested int, used Budget, budget int) error {
	return firstError(withinRange("memory_mb", requested, envconfig.MinMemoryMB, envconfig.MaxMemoryMB), atMostDouble("memory_mb", current, requested), underMemoryBudget(current, requested, used, budget))
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func withinRange(field string, value, low, high int) error {
	if value >= low && value <= high {
		return nil
	}
	return apperror.Invalid(fmt.Sprintf("%s must be between %d and %d", field, low, high)).WithField(field)
}

func atMostDouble(field string, current, requested int) error {
	if requested <= current*2 {
		return nil
	}
	return apperror.Invalid(fmt.Sprintf("%s can grow to at most twice its current %d per resize", field, current)).WithField(field).
		WithHint("resize in steps of at most 2x, or change the limit with patchConfig and deploy")
}

func underMaxCPU(requested, max int) error {
	if max == 0 || requested <= max {
		return nil
	}
	return apperror.Invalid(fmt.Sprintf("cpu_millis cannot exceed %d for one workload", max)).WithField("cpu_millis").
		WithHint("ask a platform admin to raise the per-workload CPU ceiling")
}

func underMemoryBudget(current, requested int, used Budget, budget int) error {
	total := used.UsedMemoryMB - current + requested
	if budget == 0 || requested <= current || total <= budget {
		return nil
	}
	return apperror.Invalid(fmt.Sprintf("the platform's workloads would use %d MB of the %d MB memory budget", total, budget)).WithField("memory_mb").
		WithHint("free memory by shrinking another workload, or ask a platform admin to raise the budget")
}

func (u RuntimeUsecase) usedBudget(ctx context.Context, resizing string) (Budget, error) {
	live, err := u.deployments.AllLive(ctx)
	if err != nil {
		return Budget{}, err
	}
	used := 0
	for _, d := range live {
		memory, err := u.liveMemory(ctx, d)
		if err != nil {
			return Budget{}, err
		}
		used += memory
	}
	promised, err := u.promisedMemory(ctx, resizing)
	return Budget{UsedMemoryMB: used + promised}, err
}

func (u RuntimeUsecase) promisedMemory(ctx context.Context, resizing string) (int, error) {
	active, err := u.operations.ActiveResizes(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, op := range active {
		if op.Workload == resizing {
			continue
		}
		growth, err := u.pendingGrowth(ctx, op)
		if err != nil {
			return 0, err
		}
		total += growth
	}
	return total, nil
}

func (u RuntimeUsecase) pendingGrowth(ctx context.Context, op workloads.Operation) (int, error) {
	if op.MemoryMB == nil {
		return 0, nil
	}
	service, err := u.services.FindServiceByID(ctx, op.ServiceID)
	if err != nil {
		return 0, ignoreMissing(err)
	}
	spec, err := u.specs.CurrentSpec(ctx, service.Slug, op.Environment)
	return max(0, *op.MemoryMB-spec.MemoryMB), err
}

func (u RuntimeUsecase) liveMemory(ctx context.Context, d entities.Deployment) (int, error) {
	if d.Strategy == entities.StrategyRemove {
		return 0, nil
	}
	service, err := u.services.FindServiceByID(ctx, d.ServiceID)
	if err != nil {
		return 0, ignoreMissing(err)
	}
	spec, err := u.specs.CurrentSpec(ctx, service.Slug, d.Environment)
	return spec.MemoryMB, err
}

func ignoreMissing(err error) error {
	if apperror.CodeOf(err) == apperror.CodeNotFound {
		return nil
	}
	return err
}
