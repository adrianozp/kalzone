package sessions

import (
	"context"
	"time"

	"github.com/adrianozp/kalzone/app/iam/identity/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/clock"
	"github.com/adrianozp/kalzone/pkg/config"
)

type SessionStore interface {
	Create(ctx context.Context, session entities.Session) error
	Find(ctx context.Context, tokenHash string) (entities.Session, error)
	Extend(ctx context.Context, tokenHash string, expiresAt time.Time) error
	Delete(ctx context.Context, tokenHash string) error
	DeleteExpired(ctx context.Context, now time.Time) (int, error)
}

type UserReader interface {
	FindByID(ctx context.Context, id string) (entities.User, error)
}

type ServiceScope interface {
	ServiceIDsOf(ctx context.Context, userID string) ([]string, error)
}

var errUnauthenticated = apperror.New(apperror.CodeUnauthenticated, "sign in first")

type SessionsUsecase struct {
	sessions    SessionStore
	users       UserReader
	services    ServiceScope
	ttl         time.Duration
	renewWithin time.Duration
}

func NewSessionsUsecase(cfg config.Config, sessions SessionStore, users UserReader, services ServiceScope) SessionsUsecase {
	return SessionsUsecase{
		sessions: sessions, users: users, services: services, ttl: cfg.Session.TTL, renewWithin: cfg.Session.RenewWithin,
	}
}

func (u SessionsUsecase) Authenticate(ctx context.Context, token string) (entities.Authenticated, error) {
	now := clock.Now().UTC()
	session, err := u.live(ctx, token, now)
	if err != nil {
		return entities.Authenticated{}, err
	}
	user, err := u.users.FindByID(ctx, session.UserID)
	if err != nil || user.Disabled() {
		return entities.Authenticated{}, errUnauthenticated
	}
	if err := u.renewIfDue(ctx, session, user, now); err != nil {
		return entities.Authenticated{}, err
	}
	services, err := u.services.ServiceIDsOf(ctx, user.ID)
	return entities.Authenticated{User: user, Services: services, CSRFToken: session.CSRFToken}, err
}

func (u SessionsUsecase) live(ctx context.Context, token string, now time.Time) (entities.Session, error) {
	if token == "" {
		return entities.Session{}, errUnauthenticated
	}
	session, err := u.sessions.Find(ctx, entities.HashToken(token))
	if err != nil {
		return entities.Session{}, err
	}
	if !now.Before(session.ExpiresAt) {
		return entities.Session{}, errUnauthenticated
	}
	return session, nil
}

func (u SessionsUsecase) renewIfDue(ctx context.Context, session entities.Session, user entities.User, now time.Time) error {
	if session.ExpiresAt.Sub(now) > u.renewWithin {
		return nil
	}
	return u.sessions.Extend(ctx, session.TokenHash, now.Add(u.ttl))
}

func (u SessionsUsecase) SignOut(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return u.sessions.Delete(ctx, entities.HashToken(token))
}

func (u SessionsUsecase) Sweep(ctx context.Context) (int, error) {
	return u.sessions.DeleteExpired(ctx, clock.Now().UTC())
}
