# Frameworks

The library works with PSR-7 requests and responses, and `ZitadelAuth` runs on any PHP server that gives it one. The packages `zitadel/auth-laravel` and `zitadel/auth-symfony` connect it to two frameworks. The tests of the library and of each package cover the frameworks of this table.

| Framework | Package | How it connects |
| --- | --- | --- |
| Laravel 12 and 13 | `laravel/` | A service provider, the `zitadel` guard, `ZitadelRequire` middleware and the routes of web login |
| Symfony 7.4 and 8.1 | `symfony/` | A bundle with the Security component, the `ZitadelAuthFactory` and the routes of web login |

Any other framework that gives a PSR-7 request can use `ZitadelAuth` in the same way, but the tests do not cover it. A framework that needs more than this gets its own package, `zitadel/auth-<framework>`.

## Laravel

The service provider is discovered, so the settings come from `.env` and the routes from `routes/zitadel.php`. Publish them with `vendor:publish` when you want to change them. The cache store must have locks and be shared when more than one process runs. See [the Laravel package](../laravel/README.md).

## Symfony

The bundle needs SecurityBundle, a shared cache pool and, with more than one server, a shared lock store. Import its routes in `config/routes.yaml` of your application. See [the Symfony package](../symfony/README.md).
