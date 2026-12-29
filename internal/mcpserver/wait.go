package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/scope"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	waitName       = "wait"
	timeKind       = "time"
	longestSeconds = 120
)

var waitPaths = map[string]string{"release": "/releases/:id", "deployment": "/deployments/:id", "request": "/requests/:id", "operation": "/operations/:id"}

var waitArguments = []string{"kind", "id", "seconds"}

var waitInputSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"kind":    map[string]any{"type": "string", "enum": []any{"release", "deployment", "request", "operation", timeKind}, "description": "what the id names, or time to only let the seconds pass"},
		"id":      map[string]any{"type": "string", "description": "the release, deployment, operation or change request id; not needed for time"},
		"seconds": map[string]any{"type": "integer", "minimum": 1, "maximum": longestSeconds, "default": longestSeconds, "description": "how long to wait at most"},
	},
	"required":             []string{"kind"},
	"additionalProperties": false,
}

func waitTool() Tool {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(bool)}
	definition := &mcp.Tool{
		Name:        waitName,
		Description: "Wait until a release is built, a deployment finishes, a restart or resize finishes or a change request is decided, then answer with it. Kind time only lets the seconds pass, such as before reading a metric again after a change. Needs scope read.",
		InputSchema: waitInputSchema, Annotations: readOnly,
	}
	return Tool{Definition: definition, Scope: scope.Read, run: runWait}
}

func runWait(ctx context.Context, engine http.Handler, origin *http.Request, args map[string]any) *mcp.CallToolResult {
	if err := checkNames(args, func(name string) bool { return slices.Contains(waitArguments, name) }); err != nil {
		return failure(err)
	}
	seconds, err := secondsOf(args["seconds"])
	if err != nil {
		return failure(err)
	}
	if stringOf(args["kind"]) == timeKind {
		return letTimePass(ctx, seconds)
	}
	return waitForThing(ctx, engine, origin, args, seconds)
}

func letTimePass(ctx context.Context, seconds int) *mcp.CallToolResult {
	select {
	case <-ctx.Done():
		return failure(apperror.Invalid("the wait was cancelled"))
	case <-time.After(time.Duration(seconds) * time.Second):
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf(`{"waited_seconds":%d}`, seconds)}}}
	}
}

func waitForThing(ctx context.Context, engine http.Handler, origin *http.Request, args map[string]any, seconds int) *mcp.CallToolResult {
	path, ok := waitPaths[stringOf(args["kind"])]
	if !ok {
		return failure(apperror.Invalid("kind must be release, deployment, request, operation or time").WithField("kind"))
	}
	id := stringOf(args["id"])
	if id == "" {
		return failure(apperror.Invalid("id is required").WithField("id"))
	}
	get := call{method: http.MethodGet, path: path, input: input{Path: []string{"id"}, Query: []string{waitProperty}}}
	return get.run(ctx, engine, origin, map[string]any{"id": id, waitProperty: strconv.Itoa(seconds) + "s"})
}

func stringOf(value any) string {
	s, _ := value.(string)
	return s
}

func secondsOf(value any) (int, *apperror.AppError) {
	if value == nil {
		return longestSeconds, nil
	}
	number, ok := value.(json.Number)
	seconds, err := number.Int64()
	if !ok || err != nil || seconds < 1 || seconds > longestSeconds {
		return 0, apperror.Invalid("seconds must be a whole number from 1 to 120").WithField("seconds")
	}
	return int(seconds), nil
}
