# zitadel/auth

Authentication for PHP 8.5: web login, sessions, logout, route guards and API protection with ZITADEL.

## Commands

Run them from this directory.

- `composer test`: PHPUnit.
- `composer spec`: the end-to-end specs in `spec/`. They need Docker.
- `composer lint`: PHPStan (level 10, with the strict rules), Rector as a dry run and composer-unused.
- `composer format`: fix the style. `composer format:check` only checks it.

## Rules

- `src/Policy/` and `src/Client/` are the only parts that use `mcp/sdk`. It is a `suggest` dependency. `src/Policy/functions.php` holds the only public functions (`roles`, `scopes`, `coaz`, `arg`, `create`, `mcp`, `caller`), so they keep their short names.
- Public names start with `Zitadel`. Interfaces end in `Interface`.
- One class in each file (PSR-4).
- PHPStan ignores, `@var` overrides and silencing casts are not allowed.
- Secrets and tokens never appear in messages, logs or dumps.
- Cookie, record and sealed value formats are shared with the Go, Rust and Node libraries. Change them together.
- `laravel/` is the package `zitadel/auth-laravel`, with its own Composer project and commands.
- `symfony/` is the bundle `zitadel/auth-symfony`, with its own Composer project and commands.
- The package `zitadel/auth` includes MCP and works with PSR-15 without another package. Each framework gets its own package, `zitadel/auth-<framework>`, that depends on it. Keep the list of supported frameworks in `README.md` and `SKILL.md` current.

## Dev container

- `turbo run lint build test --filter=@zitadel/auth-php` runs the `make` targets of those names in `.devcontainer/`, as CI does; it needs Docker.
- Add a new check to a `make` target and a new tool to `.devcontainer/`, never to a workflow.
