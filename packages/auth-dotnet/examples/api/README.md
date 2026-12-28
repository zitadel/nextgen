# API example

An API with `/orders`, which needs a token with the scope `orders:read`, and `/admin/orders`, which also needs the role `admin`. It serves its RFC 9728 document.

Copy `.env.example` to `.env`, fill it in, and run:

```sh
set -a && . ./.env && set +a
dotnet run
curl -i http://localhost:3000/orders
```

A call without a token returns 401 with a `WWW-Authenticate` header.
