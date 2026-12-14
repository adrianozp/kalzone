package remediator

import (
	_ "embed"
	"encoding/json"
	"strings"
	"text/template"
)

//go:embed prompt.md
var promptSource string

var promptTemplate = template.Must(template.New("prompt").Parse(promptSource))

type promptData struct {
	Alert       string
	Service     string
	Environment string
	Alerts      string
}

func Prompt(g Group) (string, error) {
	alerts, err := json.MarshalIndent(g.Alerts, "", "  ")
	if err != nil {
		return "", err
	}
	first := g.Alerts[0]
	data := promptData{Alert: first.Name, Service: first.Service, Environment: first.Environment, Alerts: string(alerts)}
	var b strings.Builder
	err = promptTemplate.Execute(&b, data)
	return b.String(), err
}
