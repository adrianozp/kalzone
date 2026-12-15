package agentauth

import (
	"context"
	"crypto/subtle"
	"regexp"
	"strings"

	"github.com/adrianozp/kalzone/internal/httperror"
	"github.com/adrianozp/kalzone/internal/httpserver"
	"github.com/adrianozp/kalzone/pkg/agentapi"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/config"
	"github.com/gin-gonic/gin"
)

const agentKey = "platform.agent"

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,62}$`)

var (
	errNoAgents   = apperror.New(apperror.CodeNotConfigured, "agents are not configured on this control plane")
	errAgentToken = apperror.New(apperror.CodeUnauthenticated, "invalid agent token")
	errAgentName  = apperror.Invalid("X-Agent-Name must be a lowercase host name")
)

type Heartbeat interface {
	Heartbeat(ctx context.Context, name, version string) error
}

type Guard struct {
	token     []byte
	heartbeat Heartbeat
}

func NewGuard(cfg config.Config, heartbeat Heartbeat) Guard {
	return Guard{token: []byte(cfg.Agent.Token), heartbeat: heartbeat}
}

func (g Guard) Group(public httpserver.Public) *gin.RouterGroup {
	return public.Group("/agent/v1", g.Check)
}

func (g Guard) Check(c *gin.Context) {
	name, err := g.admit(c)
	if err == nil {
		err = g.heartbeat.Heartbeat(c.Request.Context(), name, c.GetHeader(agentapi.VersionHeader))
	}
	if err != nil {
		httperror.Abort(c, err)
		return
	}
	c.Set(agentKey, name)
}

func (g Guard) admit(c *gin.Context) (string, error) {
	if len(g.token) == 0 {
		return "", errNoAgents
	}
	sent, _ := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if subtle.ConstantTimeCompare([]byte(sent), g.token) != 1 {
		return "", errAgentToken
	}
	name := c.GetHeader(agentapi.NameHeader)
	if !namePattern.MatchString(name) {
		return "", errAgentName
	}
	return name, nil
}

func Name(c *gin.Context) string {
	return c.GetString(agentKey)
}
