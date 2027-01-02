package echoauth_test

import (
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	echoauth "go.zitadel.com/auth/echo"
)

// An Echo application protects a route.
func ExampleRegister() {
	a, err := auth.New(config.ZitadelAuthConfig{Issuer: "https://zitadel.example.com", ClientID: "app"})
	if err != nil {
		fmt.Println(err)
		return
	}
	e := echo.New()
	echoauth.Register(e, a)
	e.GET("/orders", func(c *echo.Context) error {
		return c.String(http.StatusOK, string(echoauth.CurrentPrincipal(c).ID()))
	}, echoauth.Require(a.Guards().Login()))
	fmt.Println("ready")
	// Output: ready
}
