package entities

import "time"

type User struct {
	ID           string
	GitHubID     int64
	Login        string
	Name         string
	AvatarURL    string
	Admin        bool
	CreatedAt    time.Time
	LastLoginAt  time.Time
	PasswordHash string
	DisabledAt   *time.Time
}

type Session struct {
	TokenHash string
	CSRFToken string
	UserID    string
	CreatedAt time.Time
	ExpiresAt time.Time
}

type GitHubUser struct {
	ID        int64
	Login     string
	Name      string
	AvatarURL string
}

type IssuedSession struct {
	Token     string
	CSRFToken string
	ExpiresAt time.Time
}

func (u User) Disabled() bool {
	return u.DisabledAt != nil
}

func (u User) Local() bool {
	return u.PasswordHash != ""
}

type NewTeam struct {
	ID        string
	Slug      string
	Name      string
	CreatedAt time.Time
}
