package entities

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type TraceSummary struct {
	TraceID     string
	RootService string
	RootName    string
	Start       time.Time
	DurationMS  int64
	Error       bool
}

type Span struct {
	Service    string
	Name       string
	Start      time.Time
	DurationMS float64
	Status     string
	Attributes map[string]any
}

func TraceQL(workloads []string, minDurationMS int, errorsOnly bool) string {
	conditions := []string{serviceCondition(workloads)}
	if minDurationMS > 0 {
		conditions = append(conditions, "duration > "+strconv.Itoa(minDurationMS)+"ms")
	}
	if errorsOnly {
		conditions = append(conditions, "status = error")
	}
	return "{ " + strings.Join(conditions, " && ") + " } | select(status, name, resource.service.name)"
}

func serviceCondition(workloads []string) string {
	if len(workloads) == 1 {
		return "resource.service.name = " + strconv.Quote(workloads[0])
	}
	quoted := make([]string, len(workloads))
	for i, w := range workloads {
		quoted[i] = regexp.QuoteMeta(w)
	}
	return "resource.service.name =~ " + strconv.Quote("^(?:"+strings.Join(quoted, "|")+")$")
}

type nanos int64

func (n *nanos) UnmarshalJSON(b []byte) error {
	value, err := strconv.ParseInt(strings.Trim(string(b), `"`), 10, 64)
	*n = nanos(value)
	return err
}

type setSpan struct {
	Name       string          `json:"name"`
	Start      nanos           `json:"startTimeUnixNano"`
	Attributes []otlpAttribute `json:"attributes"`
}

type spanSet struct {
	Spans []setSpan `json:"spans"`
}

func (s setSpan) service() string {
	if name := attributeValue(s.Attributes, "resource.service.name"); name != "" {
		return name
	}
	return attributeValue(s.Attributes, "service.name")
}

func (s setSpan) spanName() string {
	if s.Name != "" {
		return s.Name
	}
	return attributeValue(s.Attributes, "name")
}

func earliestSpan(sets []spanSet) (setSpan, bool) {
	var spans []setSpan
	for _, set := range sets {
		spans = append(spans, set.Spans...)
	}
	if len(spans) == 0 {
		return setSpan{}, false
	}
	return slices.MinFunc(spans, func(a, b setSpan) int { return cmp.Compare(a.Start, b.Start) }), true
}

func (s spanSet) hasError() bool {
	for _, span := range s.Spans {
		if attributeValue(span.Attributes, "status") == "error" {
			return true
		}
	}
	return false
}

type foundTrace struct {
	SpanSet     *spanSet  `json:"spanSet"`
	SpanSets    []spanSet `json:"spanSets"`
	TraceID     string    `json:"traceID"`
	RootService string    `json:"rootServiceName"`
	RootName    string    `json:"rootTraceName"`
	Start       nanos     `json:"startTimeUnixNano"`
	DurationMS  int64     `json:"durationMs"`
}

func (t foundTrace) allSets() []spanSet {
	sets := append([]spanSet{}, t.SpanSets...)
	if t.SpanSet != nil {
		sets = append(sets, *t.SpanSet)
	}
	return sets
}

type searchAnswer struct {
	Traces []foundTrace `json:"traces"`
}

func ParseTraceSummaries(body []byte, limit int, workloads map[string]bool) ([]TraceSummary, error) {
	var answer searchAnswer
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, err
	}
	items := []TraceSummary{}
	for _, t := range answer.Traces {
		sets := t.allSets()
		root := visibleRoot(sets, t.RootService, t.RootName, workloads)
		items = append(items, TraceSummary{
			TraceID: t.TraceID, RootService: root.service(), RootName: root.spanName(),
			Start: time.Unix(0, int64(t.Start)).UTC(), DurationMS: t.DurationMS, Error: anyError(sets),
		})
	}
	return items[:min(len(items), limit)], nil
}

func visibleRoot(sets []spanSet, service, name string, workloads map[string]bool) setSpan {
	if workloads[service] {
		return setSpan{Name: name, Attributes: []otlpAttribute{{Key: "resource.service.name", Value: map[string]any{"stringValue": service}}}}
	}
	span, _ := earliestSpan(sets)
	return span
}

func anyError(sets []spanSet) bool {
	for _, set := range sets {
		if set.hasError() {
			return true
		}
	}
	return false
}

type otlpAttribute struct {
	Key   string         `json:"key"`
	Value map[string]any `json:"value"`
}

type otlpSpan struct {
	Name   string `json:"name"`
	Start  nanos  `json:"startTimeUnixNano"`
	End    nanos  `json:"endTimeUnixNano"`
	Status struct {
		Code any `json:"code"`
	} `json:"status"`
	Attributes []otlpAttribute `json:"attributes"`
}

type otlpResourceSpans struct {
	Resource struct {
		Attributes []otlpAttribute `json:"attributes"`
	} `json:"resource"`
	ScopeSpans []struct {
		Spans []otlpSpan `json:"spans"`
	} `json:"scopeSpans"`
}

type traceAnswer struct {
	Batches       []otlpResourceSpans `json:"batches"`
	ResourceSpans []otlpResourceSpans `json:"resourceSpans"`
}

func ParseSpans(body []byte, services map[string]bool) ([]Span, error) {
	var answer traceAnswer
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, err
	}
	spans := []Span{}
	for _, group := range append(answer.Batches, answer.ResourceSpans...) {
		service := attributeValue(group.Resource.Attributes, "service.name")
		if !services[service] {
			continue
		}
		spans = append(spans, groupSpans(group, service)...)
	}
	return spans, nil
}

func groupSpans(group otlpResourceSpans, service string) []Span {
	var spans []Span
	for _, scoped := range group.ScopeSpans {
		for _, s := range scoped.Spans {
			spans = append(spans, toSpan(s, service))
		}
	}
	return spans
}

func toSpan(s otlpSpan, service string) Span {
	return Span{
		Service: service, Name: s.Name, Start: time.Unix(0, int64(s.Start)).UTC(),
		DurationMS: float64(s.End-s.Start) / float64(time.Millisecond),
		Status:     spanStatus(s.Status.Code), Attributes: attributeMap(s.Attributes),
	}
}

func spanStatus(code any) string {
	switch strings.TrimPrefix(strings.ToUpper(toString(code)), "STATUS_CODE_") {
	case "ERROR", "2":
		return "error"
	case "OK", "1":
		return "ok"
	}
	return "unset"
}

func toString(v any) string {
	switch value := v.(type) {
	case string:
		return value
	case float64:
		return strconv.Itoa(int(value))
	}
	return ""
}

func attributeValue(attrs []otlpAttribute, key string) string {
	for _, a := range attrs {
		if a.Key == key {
			return toString(firstValue(a.Value))
		}
	}
	return ""
}

func attributeMap(attrs []otlpAttribute) map[string]any {
	out := make(map[string]any, len(attrs))
	for _, a := range attrs {
		out[a.Key] = firstValue(a.Value)
	}
	return out
}

func firstValue(typed map[string]any) any {
	for _, v := range typed {
		return v
	}
	return nil
}
