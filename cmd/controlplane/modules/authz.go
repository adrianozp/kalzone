package modules

import (
	"github.com/adrianozp/kalzone/app/iam/access/usecases/source"
	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/environments"
	"go.uber.org/fx"
)

func Authz() fx.Option {
	return fx.Provide(
		authz.NewPolicy,
		func(s source.RoleSource) authz.RoleReader { return s },
		func(u environments.EnvironmentsUsecase) authz.ProtectionReader { return u },
	)
}
