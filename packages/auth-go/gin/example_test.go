package ginauth_test

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	ginauth "go.zitadel.com/auth/gin"
)

// A Gin application protects a route.
func ExampleRegister() {
	a, err := auth.New(config.ZitadelAuthConfig{Issuer: "https://zitadel.example.com", ClientID: "app"})
	if err != nil {
		fmt.Println(err)
		return
	}
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	ginauth.Register(router, a)
	router.GET("/orders", ginauth.Require(a.Guards().Login()), func(c *gin.Context) {
		c.String(http.StatusOK, string(ginauth.CurrentPrincipal(c).ID()))
	})
	fmt.Println("ready")
	// Output: ready
}
