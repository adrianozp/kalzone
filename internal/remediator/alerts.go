package remediator

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type Alert struct {
	Name        string            `json:"name"`
	Service     string            `json:"service"`
	Environment string            `json:"environment"`
	Summary     string            `json:"summary"`
	Labels      map[string]string `json:"labels"`
	StartsAt    time.Time         `json:"starts_at"`
}

type Group struct {
	Key    string
	Alerts []Alert
}

type grafanaPayload struct {
	Status   string         `json:"status"`
	GroupKey string         `json:"groupKey"`
	Alerts   []grafanaAlert `json:"alerts"`
}

type grafanaAlert struct {
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	StartsAt    time.Time         `json:"startsAt"`
}

var colour = regexp.MustCompile(`-(blue|green)$`)

func ParseGrafana(body []byte) (Group, bool, error) {
	var p grafanaPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return Group{}, false, fmt.Errorf("remediator: alert payload: %w", err)
	}
	alerts := firing(p.Alerts)
	if p.Status != "firing" || len(alerts) == 0 {
		return Group{}, false, nil
	}
	return Group{Key: groupKey(p.GroupKey, alerts[0]), Alerts: alerts}, true, nil
}

func firing(in []grafanaAlert) []Alert {
	var out []Alert
	for _, a := range in {
		if a.Status == "firing" {
			out = append(out, toAlert(a))
		}
	}
	return out
}

func toAlert(a grafanaAlert) Alert {
	service, environment := workloadOf(a.Labels)
	return Alert{
		Name: a.Labels["alertname"], Service: service, Environment: environment,
		Summary: a.Annotations["summary"], Labels: a.Labels, StartsAt: a.StartsAt,
	}
}

func workloadOf(labels map[string]string) (string, string) {
	name := labels["app"]
	if name == "" {
		name = colour.ReplaceAllString(labels["name"], "")
	}
	cut := strings.LastIndex(name, "-")
	if cut <= 0 {
		return name, ""
	}
	return name[:cut], name[cut+1:]
}

func groupKey(key string, first Alert) string {
	if key != "" {
		return key
	}
	return first.Name + "/" + first.Service + "/" + first.Environment
}
