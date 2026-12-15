package modules

import (
	requestsHandler "github.com/adrianozp/kalzone/app/governance/approvals/handlers/requests"
	approvalsCron "github.com/adrianozp/kalzone/app/governance/approvals/repositories/cron"
	approvalsDatabase "github.com/adrianozp/kalzone/app/governance/approvals/repositories/database"
	approvalsDeploy "github.com/adrianozp/kalzone/app/governance/approvals/repositories/deploy"
	approvalsConfig "github.com/adrianozp/kalzone/app/governance/approvals/repositories/envconfig"
	approvalsMysql "github.com/adrianozp/kalzone/app/governance/approvals/repositories/mysql"
	approvalsQueue "github.com/adrianozp/kalzone/app/governance/approvals/repositories/queue"
	"github.com/adrianozp/kalzone/app/governance/approvals/usecases/requests"
	"github.com/adrianozp/kalzone/app/governance/approvals/usecases/submit"
	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/iam/identity/usecases/tokens"
	"github.com/adrianozp/kalzone/app/resources/cron/usecases/crons"
	"github.com/adrianozp/kalzone/app/resources/database/usecases/databases"
	"github.com/adrianozp/kalzone/app/resources/queue/usecases/queues"
	"github.com/adrianozp/kalzone/app/services/deploy/usecases/deployments"
	"github.com/adrianozp/kalzone/app/services/envconfig/usecases/configs"
	"github.com/adrianozp/kalzone/internal/discord"
	"github.com/adrianozp/kalzone/internal/eventbus"
	"github.com/adrianozp/kalzone/internal/httpserver/wait"
	"github.com/adrianozp/kalzone/internal/sweeper"
	"github.com/adrianozp/kalzone/pkg/approval"
	"go.uber.org/fx"
)

func Approvals() fx.Option {
	return fx.Options(
		fx.Provide(
			approvalsMysql.NewRequestRepository, discord.NewNotifier, submit.NewSubmitUsecase, requests.NewRequestsUsecase,
			approvalsConfig.NewExecutor, approvalsDeploy.NewExecutor, approvalsQueue.NewExecutor, approvalsDatabase.NewExecutor, approvalsCron.NewExecutor, executors,
			requestsHandler.NewRequestsHandler,
		),
		approvalsInjections(),
		submitInjections(),
		fx.Invoke(requestsHandler.RegisterRequestsRoutes, startApprovalsSweeper),
	)
}

func approvalsInjections() fx.Option {
	return fx.Provide(
		func(r approvalsMysql.RequestRepository) submit.Store { return r },
		func(r approvalsMysql.RequestRepository) requests.Store { return r },
		func(n discord.Notifier) submit.Notifier { return n },
		func(b *eventbus.Bus) submit.Publisher { return b },
		func(b *eventbus.Bus) requests.Publisher { return b },
		func(p authz.Policy) requests.Authorizer { return p },
		func(u tokens.TokensUsecase) requests.TokenActors { return u },
		func(u configs.ConfigUsecase) approvalsConfig.Configs { return u },
		func(u deployments.DeploymentsUsecase) approvalsDeploy.Deployments { return u },
		func(u queues.QueuesUsecase) approvalsQueue.Queues { return u },
		func(u databases.DatabasesUsecase) approvalsDatabase.Databases { return u },
		func(u crons.CronsUsecase) approvalsCron.Crons { return u },
		func(u requests.RequestsUsecase) requestsHandler.Requests { return u },
		func(u requests.RequestsUsecase) wait.Requests { return u },
	)
}

func submitInjections() fx.Option {
	return fx.Provide(
		func(u submit.SubmitUsecase) configs.Requests { return u },
		func(u submit.SubmitUsecase) deployments.Requests { return u },
		func(u submit.SubmitUsecase) queues.Requests { return u },
		func(u submit.SubmitUsecase) databases.Requests { return u },
		func(u submit.SubmitUsecase) crons.Requests { return u },
	)
}

func executors(c approvalsConfig.Executor, d approvalsDeploy.Executor, q approvalsQueue.Executor, db approvalsDatabase.Executor, cr approvalsCron.Executor) requests.Executors {
	return requests.Executors{
		approval.KindConfigRevise: c, approval.KindSecretSet: c, approval.KindSecretUnset: c,
		approval.KindDeploy: d, approval.KindPromote: d, approval.KindRollback: d, approval.KindConfigApply: d, approval.KindRemove: d,
		approval.KindQueueCreate: q, approval.KindQueueUpdate: q, approval.KindQueueDelete: q,
		approval.KindDatabaseCreate: db, approval.KindDatabaseAttach: db, approval.KindDatabaseDetach: db, approval.KindDatabaseDelete: db,
		approval.KindCronCreate: cr, approval.KindCronUpdate: cr, approval.KindCronDelete: cr,
	}
}

func startApprovalsSweeper(lc fx.Lifecycle, u requests.RequestsUsecase) {
	sweeper.Start(lc, "approvals", u)
}
