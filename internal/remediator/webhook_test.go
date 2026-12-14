package remediator_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/adrianozp/kalzone/internal/remediator"
	"github.com/stretchr/testify/require"
)

type offers struct {
	accept bool
	got    []remediator.Group
}

func (o *offers) Offer(g remediator.Group) bool {
	o.got = append(o.got, g)
	return o.accept
}

func post(h http.Handler, auth string, body []byte) int {
	req := httptest.NewRequest(http.MethodPost, "/alerts", bytes.NewReader(body))
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func Test_Webhook_RefusesAnAlertWithoutTheSecret(t *testing.T) {
	queue := &offers{accept: true}
	hook := remediator.NewWebhook("s3cret", queue)

	require.Equal(t, http.StatusUnauthorized, post(hook, "", firingPayload(t)))
	require.Equal(t, http.StatusUnauthorized, post(hook, "Bearer wrong", firingPayload(t)))
	require.Empty(t, queue.got)
}

func Test_Webhook_QueuesAFiringGroup(t *testing.T) {
	queue := &offers{accept: true}
	hook := remediator.NewWebhook("s3cret", queue)

	status := post(hook, "Bearer s3cret", firingPayload(t))

	require.Equal(t, http.StatusAccepted, status)
	require.Len(t, queue.got, 1)
	require.Len(t, queue.got[0].Alerts, 2)
}

func Test_Webhook_AnswersOKForAGroupAlreadyHandled(t *testing.T) {
	hook := remediator.NewWebhook("s3cret", &offers{accept: false})

	require.Equal(t, http.StatusOK, post(hook, "Bearer s3cret", firingPayload(t)))
}

func Test_Webhook_IgnoresAResolvedGroup(t *testing.T) {
	queue := &offers{accept: true}
	hook := remediator.NewWebhook("s3cret", queue)
	body := []byte(`{"status":"resolved","alerts":[]}`)

	require.Equal(t, http.StatusOK, post(hook, "Bearer s3cret", body))
	require.Empty(t, queue.got)
}

func Test_Webhook_RefusesABodyThatIsNotJSON(t *testing.T) {
	hook := remediator.NewWebhook("s3cret", &offers{accept: true})

	require.Equal(t, http.StatusBadRequest, post(hook, "Bearer s3cret", []byte("{")))
}
