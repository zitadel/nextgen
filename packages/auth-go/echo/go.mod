module go.zitadel.com/auth/echo

go 1.27.0

require (
	github.com/labstack/echo/v5 v5.5.0
	go.zitadel.com/auth v0.0.0
)

require golang.org/x/time v0.16.0 // indirect

replace go.zitadel.com/auth => ../
