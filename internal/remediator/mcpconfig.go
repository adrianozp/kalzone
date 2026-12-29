package remediator

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	mcpConfigFile = "mcp.json"
	toolTimeout   = 150 * time.Second
)

var readTools = []string{
	"getWhoami", "listServices", "getService", "listEnvironments", "getConfig", "listRevisions", "searchConfig",
	"getRuntime", "listLogs", "listDeployments", "getDeployment", "listDeploymentEvents", "listReleases",
	"getRelease", "listQueues", "getQueue", "getQueueStats", "listQueueVersions", "listDeadLetters",
	"listCrons", "getCron", "listCronRuns", "listDatabases", "getDatabase", "listResources",
	"listAuditEvents", "listRequests", "getRequest", "listIncidents", "getIncident", "getOperation",
	"queryMetrics", "searchTraces", "getTrace",
}

var actionTools = []string{
	"rollbackDeployment", "pauseQueue", "resumeQueue", "restartService", "resizeService", "wait",
	"createIncident", "finishIncident",
}

type mcpConfig struct {
	Servers map[string]mcpServer `json:"mcpServers"`
}

type mcpServer struct {
	Type    string            `json:"type"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Timeout int64             `json:"timeout"`
}

func AllowedTools() []string {
	var tools []string
	for _, name := range append(append([]string{}, readTools...), actionTools...) {
		tools = append(tools, "mcp__kalzone__"+name)
	}
	return tools
}

func writeMCPConfig(dir, kalzoneURL, token string) (string, error) {
	server := mcpServer{
		Type: "http", URL: strings.TrimRight(kalzoneURL, "/") + "/mcp",
		Headers: map[string]string{"Authorization": "Bearer " + token},
		Timeout: toolTimeout.Milliseconds(),
	}
	body, err := json.Marshal(mcpConfig{Servers: map[string]mcpServer{"kalzone": server}})
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, mcpConfigFile)
	return path, os.WriteFile(path, body, 0o600)
}
