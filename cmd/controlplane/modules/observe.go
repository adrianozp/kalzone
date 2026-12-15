package modules

import (
	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/iam/identity/usecases/users"
	"github.com/adrianozp/kalzone/app/resources/database/usecases/databases"
	queues "github.com/adrianozp/kalzone/app/resources/queue/usecases/queues"
	logsHandler "github.com/adrianozp/kalzone/app/runtime/observe/handlers/logs"
	"github.com/adrianozp/kalzone/app/runtime/observe/handlers/proxy"
	"github.com/adrianozp/kalzone/app/runtime/observe/handlers/sync"
	telemetryHandler "github.com/adrianozp/kalzone/app/runtime/observe/handlers/telemetry"
	observeCatalog "github.com/adrianozp/kalzone/app/runtime/observe/repositories/catalog"
	"github.com/adrianozp/kalzone/app/runtime/observe/repositories/grafana"
	"github.com/adrianozp/kalzone/app/runtime/observe/repositories/pushgateway"
	"github.com/adrianozp/kalzone/app/runtime/observe/repositories/upstream"
	"github.com/adrianozp/kalzone/app/runtime/observe/usecases/dashboards"
	"github.com/adrianozp/kalzone/app/runtime/observe/usecases/health"
	"github.com/adrianozp/kalzone/app/runtime/observe/usecases/logs"
	"github.com/adrianozp/kalzone/app/runtime/observe/usecases/orgs"
	"github.com/adrianozp/kalzone/app/runtime/observe/usecases/telemetry"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/environments"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/services"
	"github.com/adrianozp/kalzone/internal/eventbus"
	"github.com/adrianozp/kalzone/pkg/config"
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
