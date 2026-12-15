package entities

import "time"

type Status string

const (
	Investigating Status = "investigating"
	Fixed         Status = "fixed"
	Escalated     Status = "escalated"
	Failed        Status = "failed"
)

const (
	MaxReportBytes  = 16 * 1024
	MaxActions      = 20
	MaxActionLength = 500
	MaxAlertLength  = 255
)

func (s Status) Final() bool {
	return s == Fixed || s == Escalated || s == Failed
}

type Incident struct {
	ID          string
	ServiceID   string
	Environment string
	Alert       string
	Services    []string
	Status      Status
	Report      string
	Actions     []string
	TokenID     string
	StartedAt   time.Time
	EndedAt     *time.Time
}

type Filter struct {
	ServiceIDs  []string
	AllServices bool
	ServiceID   string
	Status      Status
	Before      *time.Time
	BeforeID    string
	Limit       int
}
