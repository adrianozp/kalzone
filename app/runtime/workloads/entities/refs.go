package entities

type ServiceRef struct {
	ID              string
	Slug            string
	Decommissioning bool
}

type Spec struct {
	MemoryMB  int
	CPUMillis int
}

type LiveDeployment struct {
	ServiceID   string
	Environment string
	Removal     bool
}

func WorkloadName(serviceSlug, environment string) string {
	return serviceSlug + "-" + environment
}
