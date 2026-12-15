package entities

import "time"

type Agent struct {
	Name       string
	Version    string
	LastSeenAt time.Time
}
