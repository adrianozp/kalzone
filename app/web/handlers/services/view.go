package services

import (
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/web"
)

const (
	viewCookie    = "kalzone-services-view"
	viewMaxAge    = 365 * 24 * 60 * 60
	sortAttention = "attention"
	sortRelease   = "release"
	sortDeploy    = "deploy"
	sortName      = "name"
)

type SortOption struct {
	Key   string
	Label string
}

var sortOptions = []SortOption{
	{Key: sortAttention, Label: "Needs attention first"},
	{Key: sortRelease, Label: "Latest release"},
	{Key: sortDeploy, Label: "Latest deploy"},
	{Key: sortName, Label: "Name"},
}

type View struct {
	Sort string
}

type Row struct {
	web.ServiceStatus
	Role authz.Role
}

func newView(sort string) View {
	v := View{Sort: sortAttention}
	if slices.ContainsFunc(sortOptions, func(o SortOption) bool { return o.Key == sort }) {
		v.Sort = sort
	}
	return v
}

func decodeView(raw string) View {
	q, _ := url.ParseQuery(raw)
	return newView(q.Get("sort"))
}

func (v View) Encode() string {
	return url.Values{"sort": {v.Sort}}.Encode()
}

func rows(statuses []web.ServiceStatus, roles map[string]authz.Role, sort string) []Row {
	result := make([]Row, 0, len(statuses))
	for _, st := range statuses {
		result = append(result, Row{ServiceStatus: st, Role: roles[st.Service.ID]})
	}
	order := orders[sort]
	slices.SortStableFunc(result, func(a, b Row) int {
		return cmpOr(order(a, b), byName(a, b))
	})
	return result
}

var orders = map[string]func(a, b Row) int{
	sortAttention: byAttention,
	sortRelease:   newestFirst(releasedAt),
	sortDeploy:    newestFirst(deployedAt),
	sortName:      byName,
}

func cmpOr(first, second int) int {
	if first != 0 {
		return first
	}
	return second
}

func byName(a, b Row) int {
	return strings.Compare(a.Service.Name, b.Service.Name)
}

func byAttention(a, b Row) int {
	if a.Broken() == b.Broken() {
		return 0
	}
	if a.Broken() {
		return -1
	}
	return 1
}

func newestFirst(at func(Row) time.Time) func(a, b Row) int {
	return func(a, b Row) int { return at(b).Compare(at(a)) }
}

func releasedAt(r Row) time.Time {
	if latest := r.Latest(); latest != nil {
		return latest.CreatedAt
	}
	return time.Time{}
}

func deployedAt(r Row) time.Time {
	live := r.Live()
	if live == nil || live.FinishedAt == nil {
		return time.Time{}
	}
	return *live.FinishedAt
}
