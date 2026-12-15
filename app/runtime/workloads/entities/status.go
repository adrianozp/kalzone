package entities

import "time"

const (
	StaleAfter     = 60 * time.Second
	maxHealthLog   = 3
	maxHealthBytes = 500
)

func ClipHealthLog(lines []string) []string {
	lines = lines[max(0, len(lines)-maxHealthLog):]
	clipped := make([]string, 0, len(lines))
	for _, line := range lines {
		clipped = append(clipped, line[:min(len(line), maxHealthBytes)])
	}
	return clipped
}

type RuntimeStatus struct {
	ServiceID      string
	Environment    string
	Container      string
	Found          bool
	State          string
	Health         string
	HealthLog      []string
	ExitCode       int
	OOMKilled      bool
	Restarts       int
	Image          string
	MemoryLimitMB  int
	CPULimitMillis int
	StartedAt      *time.Time
	ObservedAt     time.Time
	Agent          string
}

func (s RuntimeStatus) Stale(now time.Time) bool {
	return now.Sub(s.ObservedAt) > StaleAfter
}

type Snapshot struct {
	Service     string
	Environment string
	Status      RuntimeStatus
}

type RuntimeView struct {
	Service     string
	Environment string
	Status      RuntimeStatus
	Stale       bool
	Usage       *Usage
}

type Usage struct {
	CPUMillis      int
	CPULimitMillis int
	MemoryMB       int
	MemoryLimitMB  int
}
