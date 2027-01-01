package fiberauth_test

import (
	"fmt"

	"github.com/gofiber/fiber/v3"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	fiberauth "go.zitadel.com/auth/fiber"
)

// A Fiber application protects a route.
func ExampleRegister() {
	a, err := auth.New(config.ZitadelAuthConfig{Issuer: "https://zitadel.example.com", ClientID: "app"})
	if err != nil {
		fmt.Println(err)
		return
	}
	app := fiber.New()
	fiberauth.Register(app, a)
	app.Get("/orders", fiberauth.Require(a.Guards().Login()), func(c fiber.Ctx) error {
		return c.SendString(string(fiberauth.CurrentPrincipal(c).ID()))
	})
	fmt.Println("ready")
	// Output: ready
}
