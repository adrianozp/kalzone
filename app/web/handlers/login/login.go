package login

import (
	"net/http"
	"net/url"

	"github.com/adrianozp/kalzone/app/iam/identity/usecases/accounts"
	"github.com/adrianozp/kalzone/app/web"
	"github.com/adrianozp/kalzone/internal/httpserver"
	"github.com/gin-gonic/gin"
)

var errorMessages = map[string]string{
	"state":       "Your sign-in link expired. Please try again.",
	"github":      "GitHub didn't confirm who you are. Please try again.",
	"password":    "Wrong username or password.",
	"throttled":   "Too many attempts, try again later.",
	"unavailable": "Something went wrong on our side. Try again in a moment.",
}

type data struct {
	Error     string
	Next      string
	RawNext   string
	Passwords bool
}

type LoginHandler struct {
	renderer  *web.Renderer
	passwords bool
}

func NewLoginHandler(mode accounts.Mode, renderer *web.Renderer) LoginHandler {
	return LoginHandler{renderer: renderer, passwords: !mode.GitHub}
}

func (h LoginHandler) Show(c *gin.Context) {
	d := data{
		Error: errorMessages[c.Query("error")], Next: url.QueryEscape(c.Query("next")), RawNext: c.Query("next"),
		Passwords: h.passwords,
	}
	h.renderer.Render(c, http.StatusOK, "login", web.Page{Title: "Sign in", Data: d})
}

func RegisterLoginRoutes(public httpserver.Public, h LoginHandler) {
	public.GET("/login", h.Show)
}
