package tokens

import (
	"time"

	"github.com/adrianozp/kalzone/app/iam/identity/entities"
	"github.com/adrianozp/kalzone/pkg/scope"
)

type createDTO struct {
	Name          string   `json:"name" binding:"required"`
	Scopes        []string `json:"scopes" binding:"required"`
	Services      []string `json:"services,omitempty" description:"slugs of the only services this token reaches; empty for all of its owner's"`
	Bypass        bool     `json:"bypass,omitempty"`
	ExpiresInDays int      `json:"expires_in_days,omitempty"`
}

func (d createDTO) toEntity() entities.TokenDraft {
	return entities.TokenDraft{Name: d.Name, Scopes: d.Scopes, Services: d.Services, Bypass: d.Bypass, ExpiresInDays: d.ExpiresInDays}
}

type TokenDTO struct {
	ID         string        `json:"id"`
	OwnerID    string        `json:"owner_id"`
	Name       string        `json:"name"`
	Prefix     string        `json:"prefix"`
	Scopes     []scope.Scope `json:"scopes"`
	ServiceIDs []string      `json:"service_ids,omitempty" description:"the only services this token reaches; absent for all of its owner's"`
	Bypass     bool          `json:"bypass"`
	CreatedAt  time.Time     `json:"created_at"`
	ExpiresAt  time.Time     `json:"expires_at"`
	LastUsedAt *time.Time    `json:"last_used_at,omitempty"`
	LastUsedIP string        `json:"last_used_ip,omitempty"`
	RevokedAt  *time.Time    `json:"revoked_at,omitempty"`
}

type issuedDTO struct {
	TokenDTO
	Token string `json:"token"`
}

func ToDTO(t entities.AccessToken) TokenDTO {
	return TokenDTO{
		ID: t.ID, OwnerID: t.OwnerID, Name: t.Name, Prefix: t.Prefix, Scopes: t.Scopes, ServiceIDs: t.ServiceIDs,
		Bypass: t.Bypass, CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt, LastUsedAt: t.LastUsedAt,
		LastUsedIP: t.LastUsedIP, RevokedAt: t.RevokedAt,
	}
}

type ownerDTO struct {
	ID    string `json:"id"`
	Login string `json:"login"`
	Name  string `json:"name"`
	Admin bool   `json:"admin"`
}

type tokenInfoDTO struct {
	ID         string        `json:"id" description:"the token's id, as incidents and audit events record it"`
	Name       string        `json:"name"`
	Prefix     string        `json:"prefix"`
	Scopes     []scope.Scope `json:"scopes"`
	ServiceIDs []string      `json:"service_ids,omitempty" description:"the only services this token reaches; absent for all of its owner's"`
	Bypass     bool          `json:"bypass"`
	ExpiresAt  time.Time     `json:"expires_at"`
}

type whoamiDTO struct {
	Owner ownerDTO      `json:"owner"`
	Token *tokenInfoDTO `json:"token,omitempty"`
}

func toWhoami(w entities.Whoami) whoamiDTO {
	result := whoamiDTO{Owner: ownerDTO{ID: w.User.ID, Login: w.User.Login, Name: w.User.Name, Admin: w.User.Admin}}
	if w.Token.ID == "" {
		return result
	}
	result.Token = &tokenInfoDTO{
		ID: w.Token.ID, Name: w.Token.Name, Prefix: w.Token.Prefix, Scopes: w.Token.Scopes, ServiceIDs: w.Token.ServiceIDs,
		Bypass: w.Token.Bypass, ExpiresAt: w.Token.ExpiresAt,
	}
	return result
}
