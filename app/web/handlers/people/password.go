package people

import (
	"net/http"

	identity "github.com/adrianozp/kalzone/app/iam/identity/entities"
	"github.com/adrianozp/kalzone/app/iam/identity/handlers/guard"
	"github.com/adrianozp/kalzone/app/web"
	"github.com/adrianozp/kalzone/internal/requestctx"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/gin-gonic/gin"
)

var errNoPasswordPage = apperror.NotFound("page not found")

type passwordData struct {
	Error string
}

func (h PeopleHandler) ShowPassword(c *gin.Context) {
	if !h.passwordPage(c) {
		return
	}
	h.renderPassword(c, http.StatusOK, "")
}

func (h PeopleHandler) passwordPage(c *gin.Context) bool {
	if h.passwords {
		return true
	}
	web.ErrorPage(c, h.renderer, errNoPasswordPage)
	return false
}

func (h PeopleHandler) ChangePassword(c *gin.Context) {
	if !h.passwordPage(c) {
		return
	}
	session, _ := c.Cookie(guard.SessionCookie)
	err := h.accounts.ChangePassword(c.Request.Context(), requestctx.ActorFrom(c),
		c.PostForm("current"), c.PostForm("password"), c.PostForm("confirm"), identity.HashToken(session))
	if err == nil {
		web.Done(c, "/people", "Your password was changed. Your other sessions were signed out.")
		return
	}
	status := http.StatusUnprocessableEntity
	if apperror.CodeOf(err) == apperror.CodeInternal {
		status = http.StatusInternalServerError
	}
	h.renderPassword(c, status, web.UserMessage(err))
}

func (h PeopleHandler) renderPassword(c *gin.Context, status int, problem string) {
	page := web.Page{Title: "Change password", Nav: "people", Data: passwordData{Error: problem}}
	h.renderer.Render(c, status, "password", page)
}
