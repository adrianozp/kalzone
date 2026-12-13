package entities

const (
	PlatformTenant = "platform"
	LegacyTenant   = "fake"
)

func AllTenants(services []Service, environments []string) []string {
	tenants := []string{}
	for _, svc := range services {
		for _, env := range environments {
			tenants = append(tenants, svc.Slug+"-"+env)
		}
	}
	return append(append(tenants, PlatformComponents...), PlatformTenant, LegacyTenant)
}

type TelemetryAnswer struct {
	Status      int
	ContentType string
	Body        []byte
}

type LokiCall struct {
	Method      string
	Path        string
	RawQuery    string
	ContentType string
	Body        []byte
	Tenants     []string
}
