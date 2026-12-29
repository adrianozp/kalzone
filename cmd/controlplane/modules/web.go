package modules

import (
	"github.com/adrianozp/kalzone/app/governance/approvals/usecases/requests"
	auditLookups "github.com/adrianozp/kalzone/app/governance/audit/repositories/lookups"
	"github.com/adrianozp/kalzone/app/governance/audit/usecases/query"
	accessRoles "github.com/adrianozp/kalzone/app/iam/access/repositories/mysql"
	"github.com/adrianozp/kalzone/app/iam/access/usecases/members"
	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/iam/identity/usecases/accounts"
	"github.com/adrianozp/kalzone/app/iam/identity/usecases/tokens"
	"github.com/adrianozp/kalzone/app/iam/identity/usecases/users"
	cronCatalog "github.com/adrianozp/kalzone/app/resources/cron/repositories/catalog"
	"github.com/adrianozp/kalzone/app/resources/cron/usecases/crons"
	"github.com/adrianozp/kalzone/app/resources/database/usecases/databases"
	"github.com/adrianozp/kalzone/app/resources/overview/usecases/resources"
	queueCatalog "github.com/adrianozp/kalzone/app/resources/queue/repositories/catalog"
	"github.com/adrianozp/kalzone/app/resources/queue/usecases/queues"
	"github.com/adrianozp/kalzone/app/runtime/observe/repositories/grafana"
	"github.com/adrianozp/kalzone/app/runtime/observe/usecases/health"
	"github.com/adrianozp/kalzone/app/runtime/observe/usecases/orgs"
	"github.com/adrianozp/kalzone/app/runtime/workloads/usecases/agents"
	"github.com/adrianozp/kalzone/app/runtime/workloads/usecases/platform"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/decommission"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/environments"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/services"
	"github.com/adrianozp/kalzone/app/services/deploy/usecases/deployments"
	"github.com/adrianozp/kalzone/app/services/envconfig/usecases/configs"
	"github.com/adrianozp/kalzone/app/services/release/usecases/changelogs"
	"github.com/adrianozp/kalzone/app/services/release/usecases/releases"
	"github.com/adrianozp/kalzone/app/web"
	agentsPage "github.com/adrianozp/kalzone/app/web/handlers/agents"
	auditPage "github.com/adrianozp/kalzone/app/web/handlers/audit"
	cronsPage "github.com/adrianozp/kalzone/app/web/handlers/crons"
	databasesPage "github.com/adrianozp/kalzone/app/web/handlers/databases"
	environmentPage "github.com/adrianozp/kalzone/app/web/handlers/environment"
	"github.com/adrianozp/kalzone/app/web/handlers/login"
	overviewPage "github.com/adrianozp/kalzone/app/web/handlers/overview"
	peoplePage "github.com/adrianozp/kalzone/app/web/handlers/people"
	platformPage "github.com/adrianozp/kalzone/app/web/handlers/platform"
	queuesPage "github.com/adrianozp/kalzone/app/web/handlers/queues"
	releasesPage "github.com/adrianozp/kalzone/app/web/handlers/releases"
	requestsPage "github.com/adrianozp/kalzone/app/web/handlers/requests"
	resourcesPage "github.com/adrianozp/kalzone/app/web/handlers/resources"
	servicePage "github.com/adrianozp/kalzone/app/web/handlers/service"
	servicesPage "github.com/adrianozp/kalzone/app/web/handlers/services"
	tokensPage "github.com/adrianozp/kalzone/app/web/handlers/tokens"
	"go.uber.org/fx"
)

func Web() fx.Option {
	return fx.Options(
		fx.Provide(
			web.NewRenderer, web.NewViews, viewSources, web.NewStatuses, statusSources,
			login.NewLoginHandler, overviewPage.NewOverviewHandler, servicesPage.NewServicesHandler,
			servicePage.NewServiceHandler, environmentPage.NewEnvironmentHandler,
			auditPage.NewAuditHandler, peoplePage.NewPeopleHandler,
			releasesPage.NewReleasesHandler, agentsPage.NewAgentsHandler, platformPage.NewPlatformHandler, queuesPage.NewQueuesHandler, databasesPage.NewDatabasesHandler, cronsPage.NewCronsHandler, resourcesPage.NewResourcesHandler,
			tokensPage.NewTokensHandler, requestsPage.NewRequestsHandler,
		),
		viewInjections(),
		pageInjections(),
		pageRoutes(),
	)
}

func viewInjections() fx.Option {
	return fx.Provide(
		func(u agents.AgentsUsecase) agentsPage.Agents { return u },
		func(u platform.PlatformUsecase) platformPage.Platform { return u },
		func(u platform.PlatformUsecase) servicesPage.Platform { return u },
	)
}

func viewSources(
	g accessRoles.RoleRepository, s services.ServicesUsecase, c configs.ConfigUsecase, l deployments.DeploymentsUsecase,
	e environments.EnvironmentsUsecase, u users.UsersUsecase, p authz.Policy,
) web.ViewSources {
	return web.ViewSources{Grants: g, Services: s, Configs: c, Live: l, Environments: e, Users: u, Authz: p}
}

func pageInjections() fx.Option {
	return fx.Options(overviewInjections(), catalogPageInjections(), resourcePageInjections(), peoplePageInjections(), auditPageInjections(), tokenPageInjections())
}

func resourcePageInjections() fx.Option {
	return fx.Provide(
		func(u queues.QueuesUsecase) queuesPage.Queues { return u },
		func(l queueCatalog.Lookup) queuesPage.ServiceNames { return l },
		func(h queuesPage.QueuesHandler) resourcesPage.QueueSection { return h },
		func(u databases.DatabasesUsecase) databasesPage.Databases { return u },
		func(u services.ServicesUsecase) databasesPage.Services { return u },
		func(h databasesPage.DatabasesHandler) resourcesPage.DatabaseSection { return h },
		func(u crons.CronsUsecase) cronsPage.Crons { return u },
		func(l cronCatalog.Lookup) cronsPage.ServiceNames { return l },
		func(u services.ServicesUsecase) cronsPage.Services { return u },
		func(h cronsPage.CronsHandler) resourcesPage.CronSection { return h },
		func(u resources.ResourcesUsecase) resourcesPage.Inventory { return u },
	)
}

func overviewInjections() fx.Option {
	return fx.Provide(overviewDeps)
}

func overviewDeps(s services.ServicesUsecase, q query.QueryUsecase, r requests.RequestsUsecase, d deployments.DeploymentsUsecase, a agents.AgentsUsecase) overviewPage.Deps {
	return overviewPage.Deps{Services: s, Events: q, Requests: r, Deployments: d, Agents: a}
}

func catalogPageInjections() fx.Option {
	return fx.Provide(
		func(u services.ServicesUsecase) servicesPage.Services { return u },
		serviceDeps,
		func(u services.ServicesUsecase) environmentPage.Services { return u },
		func(u configs.ConfigUsecase) environmentPage.Configs { return u },
		func(u deployments.DeploymentsUsecase) environmentPage.Deployments { return u },
		func(u releases.ReleasesUsecase) environmentPage.Releases { return u },
		func(u orgs.OrgsUsecase) environmentPage.Grafana { return u },
		func(u orgs.OrgsUsecase) web.Grafana { return u },
		func(c grafana.Client) platformPage.Grafana { return c },
		func(u services.ServicesUsecase) releasesPage.Services { return u },
		func(u releases.ReleasesUsecase) releasesPage.Releases { return u },
		func(u changelogs.ChangelogsUsecase) releasesPage.Changelogs { return u },
	)
}

func peoplePageInjections() fx.Option {
	return fx.Provide(
		func(u users.UsersUsecase) peoplePage.Users { return u },
		func(u accounts.PeopleUsecase) peoplePage.People { return u },
	)
}

func auditPageInjections() fx.Option {
	return fx.Provide(
		func(u query.QueryUsecase) auditPage.Events { return u },
		func(r auditLookups.Resolver) auditPage.FilterResolver { return r },
		func(u services.ServicesUsecase) auditPage.Services { return u },
	)
}

func tokenPageInjections() fx.Option {
	return fx.Provide(
		func(u services.ServicesUsecase) tokensPage.Services { return u },
		func(u tokens.TokensUsecase) tokensPage.Tokens { return u },
		func(u requests.RequestsUsecase) requestsPage.Requests { return u },
	)
}

func pageRoutes() fx.Option {
	return fx.Invoke(
		web.RegisterStaticRoutes, login.RegisterLoginRoutes, overviewPage.RegisterOverviewRoutes,
		servicesPage.RegisterServicesRoutes, servicePage.RegisterServiceRoutes, environmentPage.RegisterEnvironmentRoutes,
		auditPage.RegisterAuditRoutes, peoplePage.RegisterPeopleRoutes,
		releasesPage.RegisterReleasesRoutes, agentsPage.RegisterAgentsRoutes, platformPage.RegisterPlatformRoutes, queuesPage.RegisterQueuesRoutes, databasesPage.RegisterDatabasesRoutes, cronsPage.RegisterCronsRoutes, resourcesPage.RegisterResourcesRoutes,
		tokensPage.RegisterTokensRoutes, requestsPage.RegisterRequestsRoutes,
	)
}

type serviceSources struct {
	fx.In
	Services     services.ServicesUsecase
	Decommission decommission.DecommissionUsecase
	Members      members.MembersUsecase
	Users        users.UsersUsecase
	Invites      accounts.InvitesUsecase
	Mode         accounts.Mode
	Configs      configs.ConfigUsecase
	Events       query.QueryUsecase
	Queues       queues.QueuesUsecase
	Databases    databases.DatabasesUsecase
	Statuses     web.Statuses
}

func serviceDeps(s serviceSources) servicePage.Deps {
	return servicePage.Deps{
		Services: s.Services, Decommission: s.Decommission, Members: s.Members, Users: s.Users, Invites: s.Invites,
		Passwords: !s.Mode.GitHub, Configs: s.Configs, Events: s.Events, Queues: s.Queues, Databases: s.Databases, Statuses: s.Statuses,
	}
}

func statusSources(r releases.ReleasesUsecase, d deployments.DeploymentsUsecase, c configs.ConfigUsecase, db databases.DatabasesUsecase, h health.HealthUsecase, q requests.RequestsUsecase) web.StatusSources {
	return web.StatusSources{Releases: r, Deployments: d, Configs: c, Databases: db, Health: h, Requests: q}
}
