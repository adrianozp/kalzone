package entities_test

import (
	"testing"
	"time"

	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	"github.com/stretchr/testify/require"
)

func Test_TraceQL_BuildsEveryFilterCombination(t *testing.T) {
	one := []string{"api-prod"}
	many := []string{"api-dev", "web.v2-dev"}

	require.Equal(t, `{ resource.service.name = "api-prod" } | select(status, name, resource.service.name)`, entities.TraceQL(one, 0, false))
	require.Equal(t, `{ resource.service.name = "api-prod" && duration > 500ms } | select(status, name, resource.service.name)`, entities.TraceQL(one, 500, false))
	require.Equal(t, `{ resource.service.name = "api-prod" && status = error } | select(status, name, resource.service.name)`, entities.TraceQL(one, 0, true))
	require.Equal(t, `{ resource.service.name = "api-prod" && duration > 500ms && status = error } | select(status, name, resource.service.name)`, entities.TraceQL(one, 500, true))
	require.Equal(t, `{ resource.service.name =~ "^(?:api-dev|web\\.v2-dev)$" && status = error } | select(status, name, resource.service.name)`, entities.TraceQL(many, 0, true))
}

const twoBatches = `{"batches":[
 {"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"api-prod"}}]},
  "scopeSpans":[{"spans":[{"name":"GET /","startTimeUnixNano":"1700000000000000000","endTimeUnixNano":"1700000000250000000",
    "status":{"code":"STATUS_CODE_ERROR"},"attributes":[{"key":"http.status_code","value":{"intValue":"500"}}]}]}]},
 {"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"other-prod"}}]},
  "scopeSpans":[{"spans":[{"name":"secret","startTimeUnixNano":"1","endTimeUnixNano":"2","status":{}}]}]}]}`

func Test_ParseSpans_KeepsOnlyTheAllowedServicesAndReadsTheFields(t *testing.T) {
	spans, err := entities.ParseSpans([]byte(twoBatches), map[string]bool{"api-prod": true})

	require.NoError(t, err)
	require.Len(t, spans, 1)
	require.Equal(t, "api-prod", spans[0].Service)
	require.Equal(t, "GET /", spans[0].Name)
	require.Equal(t, 250.0, spans[0].DurationMS)
	require.Equal(t, "error", spans[0].Status)
	require.Equal(t, time.Unix(1700000000, 0).UTC(), spans[0].Start)
	require.Equal(t, map[string]any{"http.status_code": "500"}, spans[0].Attributes)
}

func Test_ParseSpans_ReadsTheResourceSpansKeyAndNumericStatus(t *testing.T) {
	body := `{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"api-dev"}}]},
	 "scopeSpans":[{"spans":[{"name":"x","startTimeUnixNano":1,"endTimeUnixNano":2,"status":{"code":1}}]}]}]}`

	spans, err := entities.ParseSpans([]byte(body), map[string]bool{"api-dev": true})

	require.NoError(t, err)
	require.Equal(t, "ok", spans[0].Status)
}
