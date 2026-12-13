package entities

const (
	MainOrg       = 1
	TeamOrgPrefix = "team-"
	RoleViewer    = "Viewer"
	RoleAdmin     = "Admin"
	RoleNone      = "None"
)

type OrgTeam struct {
	ID      string
	Slug    string
	Members []string
}

type Person struct {
	Login string
	Name  string
	Admin bool
}

type Datasource struct {
	UID      string
	Name     string
	Type     string
	URL      string
	Default  bool
	JSONData map[string]any
	Secure   map[string]string
}

type OrgPlan struct {
	Name        string
	Members     map[string]string
	Datasources []Datasource
	Dashboards  []map[string]any
}

type TelemetryLink struct {
	URL    string
	Tokens map[string]string
}

type OrgInputs struct {
	Teams     []OrgTeam
	People    []Person
	Services  []Service
	Telemetry TelemetryLink
}

func TeamOrgName(teamSlug string) string {
	return TeamOrgPrefix + teamSlug
}

func OrgPlans(in OrgInputs) []OrgPlan {
	plans := make([]OrgPlan, 0, len(in.Teams))
	for _, t := range in.Teams {
		plans = append(plans, teamPlan(t, in))
	}
	return plans
}

func teamPlan(t OrgTeam, in OrgInputs) OrgPlan {
	members := admins(in.People)
	for _, login := range t.Members {
		if _, admin := members[login]; !admin {
			members[login] = RoleViewer
		}
	}
	dashboards := []map[string]any{DatabaseDashboard(), QueueDashboard()}
	for _, s := range in.Services {
		if s.TeamID == t.ID {
			dashboards = append(dashboards, Dashboard(s))
		}
	}
	datasources := TeamDatasources(in.Telemetry.URL, t.Slug, in.Telemetry.Tokens[t.Slug])
	return OrgPlan{Name: TeamOrgName(t.Slug), Members: members, Datasources: datasources, Dashboards: dashboards}
}

func admins(people []Person) map[string]string {
	members := map[string]string{}
	for _, p := range people {
		if p.Admin {
			members[p.Login] = RoleAdmin
		}
	}
	return members
}

func TeamDatasources(baseURL, teamSlug, token string) []Datasource {
	base := baseURL + "/telemetry/" + teamSlug
	return []Datasource{
		withToken(Datasource{UID: "prometheus", Name: "Prometheus", Type: "prometheus", URL: base + "/prometheus", Default: true}, token),
		withToken(Datasource{UID: "loki", Name: "Loki", Type: "loki", URL: base + "/loki"}, token),
	}
}

func withToken(d Datasource, token string) Datasource {
	d.JSONData = map[string]any{"httpHeaderName1": "Authorization", "httpMethod": "POST"}
	d.Secure = map[string]string{"httpHeaderValue1": "Bearer " + token}
	return d
}

type Org struct {
	ID   int
	Name string
}

type OrgMember struct {
	UserID int
	Login  string
	Role   string
}

func MainOrgRoles(people []Person) map[string]string {
	roles := map[string]string{}
	for _, p := range people {
		roles[p.Login] = RoleNone
		if p.Admin {
			roles[p.Login] = RoleAdmin
		}
	}
	return roles
}
