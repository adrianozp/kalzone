package modules

import (
	requests "github.com/adrianozp/kalzone/app/governance/approvals/usecases/requests"
	accessRoles "github.com/adrianozp/kalzone/app/iam/access/repositories/mysql"
	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/resources/cron/usecases/crons"
	"github.com/adrianozp/kalzone/app/resources/database/usecases/databases"
	queues "github.com/adrianozp/kalzone/app/resources/queue/usecases/queues"
	"github.com/adrianozp/kalzone/app/runtime/observe/usecases/dashboards"
	"github.com/adrianozp/kalzone/app/runtime/workloads/usecases/agents"
	environmentsHandler "github.com/adrianozp/kalzone/app/services/catalog/handlers/environments"
	servicesHandler "github.com/adrianozp/kalzone/app/services/catalog/handlers/services"
	catalogAccess "github.com/adrianozp/kalzone/app/services/catalog/repositories/access"
	"github.com/adrianozp/kalzone/app/services/catalog/repositories/mysql"
	"github.com/adrianozp/kalzone/app/services/catalog/repositories/teardown"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/decommission"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/environments"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/services"
	"github.com/adrianozp/kalzone/app/services/deploy/usecases/deployments"
	"github.com/adrianozp/kalzone/app/services/release/usecases/releases"
	"github.com/adrianozp/kalzone/internal/eventbus"
	"go.uber.org/fx"
)

func Catalog() fx.Option {
	return fx.Options(
		fx.Provide(
			mysql.NewServiceRepository, mysql.NewEnvironmentRepository, catalogAccess.NewOwners,
			services.NewServicesUsecase, environments.NewEnvironmentsUsecase,
			servicesHandler.NewServicesHandler, environmentsHandler.NewEnvironmentsHandler,
		),
		catalogInjections(),
		decommissionInjections(),
		fx.Invoke(servicesHandler.RegisterServicesRoutes, environmentsHandler.RegisterEnvironmentsRoutes, subscribeDecommission),
	)
}

func decommissionInjections() fx.Option {
	return fx.Provide(
		decommission.NewDecommissionUsecase, teardown.NewHost,
		func(u services.ServicesUsecase) decommission.Services { return u },
		func(h teardown.Host) decommission.Host { return h },
		func(u deployments.DeploymentsUsecase) teardown.Deployments { return u },
		func(u agents.AgentsUsecase) teardown.Workloads { return u },
		func(u releases.ReleasesUsecase) decommission.Releases { return u },
		func(u requests.RequestsUsecase) decommission.Requests { return u },
		func(u queues.QueuesUsecase) decommission.Queues { return u },
		func(u databases.DatabasesUsecase) decommission.Databases { return u },
		func(u crons.CronsUsecase) decommission.Crons { return u },
		func(u dashboards.DashboardsUsecase) decommission.Dashboards { return u },
		func(u decommission.DecommissionUsecase) servicesHandler.Decommissioner { return u },
	)
}

func subscribeDecommission(b *eventbus.Bus, u decommission.DecommissionUsecase) {
	b.Subscribe(u)
}

func catalogInjections() fx.Option {
	return fx.Provide(
		func(r mysql.ServiceRepository) services.ServiceStore { return r },
		func(r mysql.EnvironmentRepository) environments.EnvironmentStore { return r },
		func(r accessRoles.RoleRepository) catalogAccess.RolePutter { return r },
		func(o catalogAccess.Owners) services.Owners { return o },
		func(p authz.Policy) services.Authorizer { return p },
		func(b *eventbus.Bus) services.Publisher { return b },
		func(u services.ServicesUsecase) servicesHandler.Services { return u },
		func(u environments.EnvironmentsUsecase) environmentsHandler.Environments { return u },
	)
}
