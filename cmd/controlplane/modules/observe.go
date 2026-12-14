package modules

import (
	"github.com/klzn-labs/kalzone/app/authz"
	"github.com/klzn-labs/kalzone/app/catalog/usecases/environments"
	"github.com/klzn-labs/kalzone/app/catalog/usecases/services"
	"github.com/klzn-labs/kalzone/app/database/usecases/databases"
	"github.com/klzn-labs/kalzone/app/identity/usecases/users"
	logsHandler "github.com/klzn-labs/kalzone/app/observe/handlers/logs"
	"github.com/klzn-labs/kalzone/app/observe/handlers/proxy"
	"github.com/klzn-labs/kalzone/app/observe/handlers/sync"
	telemetryHandler "github.com/klzn-labs/kalzone/app/observe/handlers/telemetry"
	observeCatalog "github.com/klzn-labs/kalzone/app/observe/repositories/catalog"
	"github.com/klzn-labs/kalzone/app/observe/repositories/grafana"
	"github.com/klzn-labs/kalzone/app/observe/repositories/pushgateway"
	"github.com/klzn-labs/kalzone/app/observe/repositories/upstream"
	"github.com/klzn-labs/kalzone/app/observe/usecases/dashboards"
	"github.com/klzn-labs/kalzone/app/observe/usecases/health"
	"github.com/klzn-labs/kalzone/app/observe/usecases/logs"
	"github.com/klzn-labs/kalzone/app/observe/usecases/orgs"
	"github.com/klzn-labs/kalzone/app/observe/usecases/telemetry"
	queues "github.com/klzn-labs/kalzone/app/queue/usecases/queues"
	"github.com/klzn-labs/kalzone/internal/eventbus"
	"github.com/klzn-labs/kalzone/pkg/config"
	"go.uber.org/fx"
)

func Observe() fx.Option {
	return fx.Options(
		fx.Provide(
			grafana.NewClient, dashboards.NewDashboardsUsecase, proxy.NewSigner, proxy.NewGrafanaProxy,
			func(c grafana.Client) dashboards.Grafana { return c },
			pushgateway.NewClient,
			func(c pushgateway.Client) dashboards.Publisher { return c },
			func(u services.ServicesUsecase, d databases.DatabasesUsecase) dashboards.Catalog {
				return observeCatalog.NewServices(u, d)
			},
			func(u dashboards.DashboardsUsecase) sync.Syncer { return u },
			sync.NewDefaultWorker,
			func(c grafana.Client, cfg config.Config) health.HealthUsecase { return health.NewHealthUsecase(c, cfg) },
		),
		observeLogs(),
		observeTelemetry(),
		observeQueries(),
		observeOrgs(),
		fx.Invoke(proxy.RegisterProxyRoutes, sync.OnStart, logsHandler.RegisterLogsRoutes, subscribeDashboards),
	)
}

func subscribeDashboards(b *eventbus.Bus, w *sync.Worker) {
	b.Subscribe(w)
}

func observeLogs() fx.Option {
	return fx.Provide(
		logsHandler.NewLogsHandler,
		func(u services.ServicesUsecase) observeCatalog.ServiceFinder { return u },
		observeCatalog.NewLookup,
		func(l observeCatalog.Lookup, p authz.Policy, c grafana.Client, cfg config.Config) logs.LogsUsecase {
			return logs.NewLogsUsecase(l, p, c, cfg.Grafana.LokiUID)
		},
		func(u logs.LogsUsecase) logsHandler.Logs { return u },
	)
}

func observeTelemetry() fx.Option {
	return fx.Options(
		fx.Provide(
			upstream.NewClient,
			func(e environments.EnvironmentsUsecase) observeCatalog.Directory {
				return observeCatalog.NewDirectory(e)
			},
			func(cfg config.Config, u services.ServicesUsecase, d databases.DatabasesUsecase, dir observeCatalog.Directory, c upstream.Client) telemetry.TelemetryUsecase {
				return telemetry.NewTelemetryUsecase(cfg.Telemetry.AllToken, observeCatalog.NewServices(u, d), dir, c)
			},
			func(u telemetry.TelemetryUsecase) telemetryHandler.Telemetry { return u },
			telemetryHandler.NewTelemetryHandler,
		),
		fx.Invoke(telemetryHandler.RegisterTelemetryRoutes),
	)
}

func observeQueries() fx.Option {
	return fx.Options(queryProviders(), fx.Invoke(telemetryHandler.RegisterQueriesRoutes))
}

func queryProviders() fx.Option {
	return fx.Provide(
		func(u services.ServicesUsecase, d databases.DatabasesUsecase, q queues.QueuesUsecase, dir observeCatalog.Directory, c upstream.Client) telemetry.QueryUsecase {
			return telemetry.NewQueryUsecase(observeCatalog.NewServices(u, d), dir, observeCatalog.NewQueues(q), c, c)
		},
		func(u telemetry.QueryUsecase) telemetryHandler.Queries { return u },
		telemetryHandler.NewQueriesHandler,
	)
}

func observeOrgs() fx.Option {
	return fx.Provide(
		func(u users.UsersUsecase) observeCatalog.Roster {
			return observeCatalog.NewRoster(u)
		},
		func(g grafana.Client, r observeCatalog.Roster) orgs.OrgsUsecase {
			return orgs.NewOrgsUsecase(g, r)
		},
		func(u orgs.OrgsUsecase) dashboards.Orgs { return u },
	)
}
