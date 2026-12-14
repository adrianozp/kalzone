package remediator

import (
	"fmt"
	"strings"
)

const maxDiscordMessage = 2000

func Messages(g Group, o Outcome, incidents []Incident) []string {
	if o.Status == Unavailable {
		return []string{message("**Remediation agent unavailable**", alertLines(g), o.Text)}
	}
	if len(incidents) == 0 {
		return []string{message("**Remediation "+o.Status+"**", alertLines(g), o.Text)}
	}
	var out []string
	for _, i := range incidents {
		heading := fmt.Sprintf("**Remediation %s**: %s on %s (%s)", i.Status, i.Alert, i.Service, i.Environment)
		out = append(out, message(heading, "incident "+i.ID, i.Report))
	}
	return out
}

func alertLines(g Group) string {
	lines := make([]string, 0, len(g.Alerts))
	for _, a := range g.Alerts {
		lines = append(lines, fmt.Sprintf("%s on %s (%s): %s", a.Name, a.Service, a.Environment, a.Summary))
	}
	return strings.Join(lines, "\n")
}

func message(heading, context, body string) string {
	full := strings.TrimSpace(heading + "\n" + context + "\n" + body)
	if len(full) <= maxDiscordMessage {
		return full
	}
	return clip(full, maxDiscordMessage-len("…")) + "…"
}
