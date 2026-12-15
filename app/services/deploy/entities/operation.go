package entities

import "time"

type OperationKind string

const (
	OperationRestart OperationKind = "restart"
	OperationResize  OperationKind = "resize"
)

type OperationStatus string

const (
	OperationPending    OperationStatus = "pending"
	OperationInProgress OperationStatus = "in_progress"
	OperationSucceeded  OperationStatus = "succeeded"
	OperationFailed     OperationStatus = "failed"
)

type Operation struct {
	ID          string
	ServiceID   string
	Service     string
	Environment string
	Workload    string
	Kind        OperationKind
	CPUMillis   *int
	MemoryMB    *int
	Status      OperationStatus
	Agent       string
	Error       string
	ActorID     string
	TokenID     string
	CreatedAt   time.Time
	FinishedAt  *time.Time
}
