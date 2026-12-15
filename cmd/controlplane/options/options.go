package options

import (
	"github.com/adrianozp/kalzone/cmd/controlplane/modules"
	"github.com/adrianozp/kalzone/internal/apispec"
	"github.com/adrianozp/kalzone/internal/db"
	"github.com/adrianozp/kalzone/internal/eventbus"
	"github.com/adrianozp/kalzone/internal/httpserver"
	"github.com/adrianozp/kalzone/internal/httpserver/wait"
	"github.com/adrianozp/kalzone/internal/mcpserver"
	"github.com/adrianozp/kalzone/internal/migrator"
	"github.com/adrianozp/kalzone/internal/secretbox"
	"github.com/adrianozp/kalzone/pkg/config"
	"go.uber.org/fx"
)

func Options() fx.Option {
	return fx.Options(Infrastructure(), appModules())
}

func appModules() fx.Option {
	return fx.Options(
		modules.Authz(),
		modules.Identity(),
		modules.Access(),
		modules.Catalog(),
		modules.EnvConfig(),
		modules.Audit(),
		modules.Release(),
		modules.Queue(),
		modules.Database(),
		modules.Cron(),
		modules.Incident(),
		modules.Resources(),
		modules.Deploy(),
		modules.Workloads(),
		modules.Approvals(),
		modules.Observe(),
		modules.Onboarding(),
		modules.Web(),
	)
}

func Infrastructure() fx.Option {
	return fx.Options(
		fx.Provide(
			config.LoadConfig,
			migrator.New,
			db.NewGormDB,
			httpserver.NewEngine,
			apispec.NewCatalog,
			httpserver.NewRoutes,
			wait.NewDrain,
			wait.NewWaiter,
			eventbus.New,
			secretbox.New,
		),
		fx.Invoke(migrator.MigrateOnStart, httpserver.RegisterDocumentRoutes, mcpserver.RegisterMCPRoutes),
	)
}
