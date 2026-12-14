package remediator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxReport = 16 * 1024

type Incident struct {
	ID          string    `json:"id"`
	Service     string    `json:"service"`
	Environment string    `json:"environment"`
	Alert       string    `json:"alert"`
	Status      string    `json:"status"`
	Report      string    `json:"report"`
	TokenID     string    `json:"token_id"`
	StartedAt   time.Time `json:"started_at"`
}

type Kalzone struct {
	base   string
	token  string
	client *http.Client
}

type whoamiBody struct {
	Token *struct {
		ID string `json:"id"`
	} `json:"token"`
}

type incidentPage struct {
	Items []Incident `json:"items"`
}

func NewKalzone(base, token string) Kalzone {
	return Kalzone{base: strings.TrimRight(base, "/") + "/api/v1", token: token, client: &http.Client{Timeout: 30 * time.Second}}
}

func (k Kalzone) TokenID(ctx context.Context) (string, error) {
	var me whoamiBody
	if err := k.do(ctx, http.MethodGet, "/whoami", nil, &me); err != nil {
		return "", err
	}
	if me.Token == nil {
		return "", fmt.Errorf("remediator: whoami names no token")
	}
	return me.Token.ID, nil
}

func (k Kalzone) Incidents(ctx context.Context, query url.Values) ([]Incident, error) {
	var page incidentPage
	err := k.do(ctx, http.MethodGet, "/incidents?"+query.Encode(), nil, &page)
	return page.Items, err
}

func (k Kalzone) Open(ctx context.Context, a Alert) (Incident, error) {
	body := map[string]any{"service": a.Service, "environment": a.Environment, "alert": clip(a.Name, 255)}
	var i Incident
	return i, k.do(ctx, http.MethodPost, "/incidents", body, &i)
}

func (k Kalzone) Finish(ctx context.Context, id, status, report string) (Incident, error) {
	body := map[string]any{"status": status, "report": clip(report, maxReport), "actions": []string{}}
	var i Incident
	return i, k.do(ctx, http.MethodPatch, "/incidents/"+url.PathEscape(id), body, &i)
}

func (k Kalzone) do(ctx context.Context, method, path string, body, out any) error {
	req, err := k.request(ctx, method, path, body)
	if err != nil {
		return err
	}
	resp, err := k.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusMultipleChoices {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("kalzone %s %s: %s %s", method, path, resp.Status, detail)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (k Kalzone) request(ctx context.Context, method, path string, body any) (*http.Request, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, k.base+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+k.token)
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

func clip(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := max(limit, 0)
	for cut > 0 && !utf8RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

func utf8RuneStart(b byte) bool {
	return b&0xC0 != 0x80
}
