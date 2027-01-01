package fiberauthtest_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"

	fiberauth "go.zitadel.com/auth/fiber"
	"go.zitadel.com/auth/fiber/fiberauthtest"
)

func TestMiddlewareGivesTheRequestTheUser(t *testing.T) {
	t.Parallel()
	app := fiber.New()
	app.Use(fiberauthtest.NewFakeUser("ada").Middleware())
	app.Get("/", func(c fiber.Ctx) error {
		s, _ := fiberauth.CurrentSession(c)
		return c.SendString(string(s.UserID))
	})
	res, err := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if string(body) != "ada" {
		t.Fatal(res.StatusCode, string(body))
	}
}
