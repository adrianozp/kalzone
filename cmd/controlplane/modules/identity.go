package modules

import (
	"context"
	"log"

	"github.com/adrianozp/kalzone/app/iam/access/usecases/source"
	"github.com/adrianozp/kalzone/app/iam/authz"
	accountsHandler "github.com/adrianozp/kalzone/app/iam/identity/handlers/accounts"
	"github.com/adrianozp/kalzone/app/iam/identity/handlers/auth"
	"github.com/adrianozp/kalzone/app/iam/identity/handlers/guard"
	"github.com/adrianozp/kalzone/app/iam/identity/handlers/me"
	tokensHandler "github.com/adrianozp/kalzone/app/iam/identity/handlers/tokens"
	usersHandler "github.com/adrianozp/kalzone/app/iam/identity/handlers/users"
	identityCatalog "github.com/adrianozp/kalzone/app/iam/identity/repositories/catalog"
	"github.com/adrianozp/kalzone/app/iam/identity/repositories/github"
	"github.com/adrianozp/kalzone/app/iam/identity/repositories/mysql"
	"github.com/adrianozp/kalzone/app/iam/identity/usecases/accounts"
	"github.com/adrianozp/kalzone/app/iam/identity/usecases/sessions"
	"github.com/adrianozp/kalzone/app/iam/identity/usecases/signin"
	"github.com/adrianozp/kalzone/app/iam/identity/usecases/tokens"
	"github.com/adrianozp/kalzone/app/iam/identity/usecases/users"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/services"
	"github.com/adrianozp/kalzone/internal/eventbus"
	"github.com/adrianozp/kalzone/internal/sweeper"
	"go.uber.org/fx"
)

func Identity() fx.Option {
	return fx.Options(
		fx.Provide(
			mysql.NewUserRepository, mysql.NewSessionRepository, mysql.NewTokenRepository, github.NewClient,
			signin.NewSignInUsecase, sessions.NewSessionsUsecase, users.NewUsersUsecase, tokens.NewTokensUsecase,
			identityCatalog.NewServices, auth.NewAuthHandler, usersHandler.NewUsersHandler, guard.NewGuards,
			tokensHandler.NewTokensHandler,
		),
		identityInjections(),
		tokenInjections(),
		Accounts(),
		fx.Invoke(auth.RegisterAuthRoutes, startSessionSweeper, me.RegisterMeRoutes, usersHandler.RegisterUsersRoutes, tokensHandler.RegisterTokensRoutes),
	)
}

func Accounts() fx.Option {
	return fx.Options(
		fx.Provide(
			accounts.NewMode, mysql.NewAccountLinkRepository, mysql.NewAccountRepository,
			accounts.NewSetupUsecase, accounts.NewPasswordSignIn, accounts.NewInvitesUsecase, accounts.NewPeopleUsecase,
			accountsHandler.NewPagesHandler, accountsHandler.NewInvitesHandler,
			func() accounts.Logger { return log.Default() },
		),
		accountStoreInjections(),
		accountHandlerInjections(),
		fx.Invoke(accountsHandler.RegisterPagesRoutes, accountsHandler.RegisterInvitesRoutes, ensureSetupLinkOnStart),
	)
}

func accountStoreInjections() fx.Option {
	return fx.Provide(
		func(r mysql.AccountLinkRepository) accounts.LinkStore { return r },
		func(r mysql.AccountLinkRepository) accounts.InviteLinks { return r },
		func(r mysql.AccountRepository) accounts.AccountStore { return r },
		func(r mysql.AccountRepository) accounts.InviteAccounts { return r },
		func(r mysql.AccountRepository) accounts.PeopleAccounts { return r },
		func(r mysql.UserRepository) accounts.UserStore { return r },
		func(r mysql.UserRepository) accounts.PeopleUsers { return r },
		func(r mysql.SessionRepository) accounts.SessionStore { return r },
		func(u tokens.TokensUsecase) accounts.TokenIssuer { return u },
		func(s identityCatalog.Services) accounts.ServiceLookup { return s },
		func(u services.ServicesUsecase) identityCatalog.ServiceGetter { return u },
		func(p authz.Policy) accounts.Authorizer { return p },
		func(b *eventbus.Bus) accounts.Publisher { return b },
		func(p accounts.PasswordSignIn) accounts.FailureClearer { return p },
	)
}

func accountHandlerInjections() fx.Option {
	return fx.Provide(
		func(u accounts.SetupUsecase) accountsHandler.Setup { return u },
		func(u accounts.InvitesUsecase) accountsHandler.InviteAccepter { return u },
		func(u accounts.InvitesUsecase) accountsHandler.Invites { return u },
		func(u accounts.PeopleUsecase) accountsHandler.PasswordResetter { return u },
		func(p accounts.PasswordSignIn) accountsHandler.PasswordSignIner { return p },
	)
}

func ensureSetupLinkOnStart(lc fx.Lifecycle, u accounts.SetupUsecase) {
	lc.Append(fx.Hook{OnStart: func(ctx context.Context) error { return u.EnsureSetupLink(ctx) }})
}

func tokenInjections() fx.Option {
	return fx.Provide(
		func(r mysql.TokenRepository) tokens.TokenStore { return r },
		func(r mysql.UserRepository) tokens.UserReader { return r },
		func(s source.RoleSource) tokens.ServiceScope { return s },
		func(s source.RoleSource) sessions.ServiceScope { return s },
		func(s identityCatalog.Services) tokens.ServiceFinder { return s },
		func(p authz.Policy) tokens.Authorizer { return p },
		func(b *eventbus.Bus) tokens.Publisher { return b },
		func(u tokens.TokensUsecase) guard.TokenAuthenticator { return u },
		func(u tokens.TokensUsecase) tokensHandler.Tokens { return u },
	)
}

func identityInjections() fx.Option {
	return fx.Provide(
		func(c github.Client) signin.GitHub { return c },
		func(c github.Client) auth.SignInStarter { return c },
		func(r mysql.UserRepository) signin.UserStore { return r },
		func(r mysql.SessionRepository) signin.SessionStore { return r },
		func(r mysql.SessionRepository) sessions.SessionStore { return r },
		func(r mysql.UserRepository) sessions.UserReader { return r },
		func(r mysql.UserRepository) users.UserStore { return r },
		func(s source.RoleSource) users.CoMembers { return s },
		func(p authz.Policy) users.Authorizer { return p },
		func(b *eventbus.Bus) users.Publisher { return b },
		func(u signin.SignInUsecase) auth.SignIner { return u },
		func(u sessions.SessionsUsecase) auth.SignOuter { return u },
		func(u sessions.SessionsUsecase) guard.Authenticator { return u },
		func(u users.UsersUsecase) usersHandler.Users { return u },
	)
}

func startSessionSweeper(lc fx.Lifecycle, u sessions.SessionsUsecase) {
	sweeper.Start(lc, "sessions", u)
}
