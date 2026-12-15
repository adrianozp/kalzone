package entities

import "strings"

const (
	MainOrg       = 1
	TeamOrgPrefix = "team-"
	RoleAdmin     = "Admin"
	RoleNone      = "None"
)

type Person struct {
	Login string
	Name  string
	Admin bool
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

func LeftoverTeamOrgs(orgs []Org) []Org {
	leftovers := []Org{}
	for _, o := range orgs {
		if strings.HasPrefix(o.Name, TeamOrgPrefix) {
			leftovers = append(leftovers, o)
		}
	}
	return leftovers
}
