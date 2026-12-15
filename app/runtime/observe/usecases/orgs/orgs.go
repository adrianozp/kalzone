package orgs

import (
	"context"
	"errors"

	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
)

type Grafana interface {
	Enabled() bool
	AdminLogin() string
	Orgs(ctx context.Context) ([]entities.Org, error)
	DeleteOrg(ctx context.Context, id int) error
	EnsureUser(ctx context.Context, p entities.Person) error
	Members(ctx context.Context, org int) ([]entities.OrgMember, error)
	SetRole(ctx context.Context, org, userID int, role string) error
}

type Roster interface {
	People(ctx context.Context) ([]entities.Person, error)
}

type OrgsUsecase struct {
	grafana Grafana
	roster  Roster
}

func NewOrgsUsecase(grafana Grafana, roster Roster) OrgsUsecase {
	return OrgsUsecase{grafana: grafana, roster: roster}
}

func (u OrgsUsecase) Enabled() bool {
	return u.grafana.Enabled()
}

func (u OrgsUsecase) Sync(ctx context.Context) error {
	if !u.Enabled() {
		return nil
	}
	people, err := u.roster.People(ctx)
	if err != nil {
		return err
	}
	return errors.Join(u.ensureUsers(ctx, people), u.syncMainOrg(ctx, entities.MainOrgRoles(people)), u.dropTeamOrgs(ctx))
}

func (u OrgsUsecase) ensureUsers(ctx context.Context, people []entities.Person) error {
	errs := []error{}
	for _, p := range people {
		errs = append(errs, u.grafana.EnsureUser(ctx, p))
	}
	return errors.Join(errs...)
}

func (u OrgsUsecase) syncMainOrg(ctx context.Context, roles map[string]string) error {
	have, err := u.grafana.Members(ctx, entities.MainOrg)
	if err != nil {
		return err
	}
	errs := []error{}
	for _, m := range have {
		role := roles[m.Login]
		if role == "" {
			role = entities.RoleNone
		}
		if m.Login != u.grafana.AdminLogin() && m.Role != role {
			errs = append(errs, u.grafana.SetRole(ctx, entities.MainOrg, m.UserID, role))
		}
	}
	return errors.Join(errs...)
}

func (u OrgsUsecase) dropTeamOrgs(ctx context.Context) error {
	existing, err := u.grafana.Orgs(ctx)
	if err != nil {
		return err
	}
	errs := []error{}
	for _, o := range entities.LeftoverTeamOrgs(existing) {
		errs = append(errs, u.grafana.DeleteOrg(ctx, o.ID))
	}
	return errors.Join(errs...)
}
