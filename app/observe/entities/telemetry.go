package entities

import "slices"

const (
	PlatformTenant = "platform"
	LegacyTenant   = "fake"
)

func VisibleScope(services []Service, queueIDs, environments []string) Scope {
	s := Scope{Services: []string{}, Environments: environments, MySQLUsers: []string{}, Schemas: []string{}, Queues: queueIDs}
	for _, svc := range services {
		s.Services = append(s.Services, svc.Slug)
		s.MySQLUsers, s.Schemas = withDatabases(s.MySQLUsers, s.Schemas, svc.Databases)
	}
	return s
}

func withDatabases(users, schemas []string, databases []Database) ([]string, []string) {
	for _, db := range databases {
		users = appendNew(users, db.User)
		schemas = appendNew(schemas, db.Schema)
	}
	return users, schemas
}

func appendNew(values []string, value string) []string {
	if slices.Contains(values, value) {
		return values
	}
	return append(values, value)
}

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
