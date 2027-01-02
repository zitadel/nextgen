# api

An API that accepts access tokens with the role admin. Send a token in the Authorization header to http://localhost:3001/orders.

Copy `.env.example` to `.env` and set the values. Then install the dependencies, load the file into the environment and start the program:

```sh
composer install
set -a; . ./.env; set +a
php -S localhost:3001 -t public public/index.php
```

Set `API_AUDIENCE` when the audience of your tokens is not the address of this program, for example to the ID of your Zitadel project. When it is not set, the library checks the address of the API.

## How it is secured

- The guard checks the signature, issuer, audience and expiry of each access token with the keys of the server.
- The resource requires the role `admin` in the active team.
- The program publishes its protected resource metadata at `/.well-known/oauth-protected-resource`, and a refusal points to it.

## Try it

[The page of the examples](../README.md) explains the mock login server. Its `make serve` in [the web example](../web/README.md) starts the mock on port 8080, and the mock gives tokens with the audience `web-example`. Set `API_AUDIENCE=web-example` in `.env` to use those tokens, and put one into `TOKEN`.

```sh
curl -i http://localhost:3001/orders
curl -i -H "Authorization: Bearer not-a-token" http://localhost:3001/orders
curl -i http://localhost:3001/.well-known/oauth-protected-resource
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3001/orders
```

The first call gets 401 without a token. The second gets 401 with the error `invalid_token`. The third gets 200 with the metadata of the resource. The fourth gets 200 with the orders of the caller.

A valid token without the role `admin` gets 403. The mock gives such a token to the client `no-role`.

## Use ZITADEL v4

The examples use the default dialect of the library, which is the one for the next version of ZITADEL. To use ZITADEL v4.2.0, which is the version this was tested with, pass the V4 dialect to the `ZitadelAuth` constructor in `public/index.php`:

```php
$auth = new ZitadelAuth(
    ZitadelAuthConfig::fromEnv($env),
    ZitadelHttpClient::from($client, $factory),
    new ZitadelMemoryCache(),
    new ZitadelAuthOptions(dialect: new ZitadelV4Dialect()),
);
```

Add `use Zitadel\Auth\Dialect\ZitadelV4Dialect;` and `use Zitadel\Auth\ZitadelAuthOptions;` to the file. ZITADEL v4 puts the ID of the project into `aud`, so set `API_AUDIENCE` to that ID.
