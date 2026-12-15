package tokens

import (
	"net/http"

	"github.com/adrianozp/kalzone/internal/apispec"
	"github.com/adrianozp/kalzone/internal/requestctx"
	"github.com/gin-gonic/gin"
)

func (h TokensHandler) Whoami(c *gin.Context) {
	who, err := h.tokens.Whoami(c.Request.Context(), requestctx.ActorFrom(c))
	apispec.Respond(c, http.StatusOK, toWhoami(who), err)
}
