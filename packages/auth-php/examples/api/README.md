# API example

An API that accepts access tokens of ZITADEL: `/orders` needs the scope `orders:read`, and `/admin/orders` also needs the role `admin`.

## ZITADEL

Create an application of the type API with a client secret. ZITADEL v4 access tokens are opaque by default, so the API asks ZITADEL about each token and needs that secret. Set `ZITADEL_PROJECT_ID` to the ID of the project, because ZITADEL v4 puts it into `aud`.

## Run

```sh
composer install
cp .env.example .env
```

Fill in `.env`. `ZITADEL_RESOURCE_URL` is `http://localhost:3001`.

```sh
set -a && . ./.env && set +a
php -S localhost:3001 -t public public/index.php
```

## Call

```sh
curl -i "http://localhost:3001/orders"
curl -i -H "Authorization: Bearer $TOKEN" "http://localhost:3001/orders"
curl "http://localhost:3001/.well-known/oauth-protected-resource"
```

Without a token the answer is 401, with a token that lacks the scope 403, and with a good token 200.
