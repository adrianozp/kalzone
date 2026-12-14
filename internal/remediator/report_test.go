package remediator_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/adrianozp/kalzone/internal/remediator"
	"github.com/stretchr/testify/require"
)

func Test_Messages_FitsALongReportInOneDiscordMessage(t *testing.T) {
	long := incident("run", "tok", "escalated", now)
	long.Report = strings.Repeat("é", 3000)

	messages := remediator.Messages(group("g"), remediator.Outcome{Status: remediator.Finished}, []remediator.Incident{long})

	require.Len(t, messages, 1)
	require.LessOrEqual(t, len(messages[0]), 2000)
	require.True(t, utf8.ValidString(messages[0]))
	require.True(t, strings.HasSuffix(messages[0], "…"))
}

func Test_Messages_SaysWhatFiredWhenThereIsNoIncident(t *testing.T) {
	g := remediator.Group{Key: "k", Alerts: []remediator.Alert{{Name: "High p95 latency", Service: "web", Environment: "prod", Summary: "p95 above 1s"}}}

	messages := remediator.Messages(g, remediator.Outcome{Status: remediator.Failed, Text: "the run timed out"}, nil)

	require.Equal(t, []string{"**Remediation failed**\nHigh p95 latency on web (prod): p95 above 1s\nthe run timed out"}, messages)
}
