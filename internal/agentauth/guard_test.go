package agentauth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/adrianozp/kalzone/internal/agentauth"
	"github.com/adrianozp/kalzone/internal/httpserver"
	"github.com/adrianozp/kalzone/pkg/agentapi"
	"github.com/adrianozp/kalzone/pkg/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type heartbeats struct{ seen []string }

func (h *heartbeats) Heartbeat(_ context.Context, name, version string) error {
	h.seen = append(h.seen, name+"@"+version)
	return nil
}

func call(token string, h *heartbeats, headers map[string]string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	guard := agentauth.NewGuard(config.Config{Agent: config.Agent{Token: token}}, h)
	guard.Group(httpserver.Public{RouterGroup: engine.Group("")}).GET("/whoami", func(c *gin.Context) {
		c.String(http.StatusOK, agentauth.Name(c))
	})
	request := httptest.NewRequest(http.MethodGet, "/agent/v1/whoami", nil)
	for k, v := range headers {
		request.Header.Set(k, v)
	}
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	return recorder
}

func valid() map[string]string {
	return map[string]string{"Authorization": "Bearer s3cr3t", agentapi.NameHeader: "vps-1", agentapi.VersionHeader: "1.2.3"}
}

func Test_Check_NoTokenConfigured_NotConfigured(t *testing.T) {
	h := &heartbeats{}
	require.Equal(t, http.StatusServiceUnavailable, call("", h, valid()).Code)
	require.Empty(t, h.seen)
}

func Test_Check_WrongToken_401(t *testing.T) {
	h := &heartbeats{}
	headers := valid()
	headers["Authorization"] = "Bearer nope"
	require.Equal(t, http.StatusUnauthorized, call("s3cr3t", h, headers).Code)
	require.Empty(t, h.seen)
}

func Test_Check_MissingToken_401(t *testing.T) {
	h := &heartbeats{}
	headers := valid()
	delete(headers, "Authorization")
	require.Equal(t, http.StatusUnauthorized, call("s3cr3t", h, headers).Code)
}

func Test_Check_BadName_Invalid(t *testing.T) {
	h := &heartbeats{}
	headers := valid()
	headers[agentapi.NameHeader] = "VPS One"
	require.Equal(t, http.StatusBadRequest, call("s3cr3t", h, headers).Code)
	require.Empty(t, h.seen)
}

func Test_Check_Valid_HeartbeatsAndSetsName(t *testing.T) {
	h := &heartbeats{}
	recorder := call("s3cr3t", h, valid())
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "vps-1", recorder.Body.String())
	require.Equal(t, []string{"vps-1@1.2.3"}, h.seen)
}
