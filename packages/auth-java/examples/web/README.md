# Web example

A web application with login, a protected page and logout. `WebApp.java` puts `ZitadelServletFilter` on every path and `ZitadelGuardFilter` on the protected ones.

`make serve` starts a mock login server with Docker and the application on <http://localhost:3000>. The values in the Makefile are test values that work only with the mock. To use your own ZITADEL, copy `.env.example` to `.env`, fill it in and run the class `WebApp` with those values.
