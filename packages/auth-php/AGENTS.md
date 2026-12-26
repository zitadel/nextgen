# zitadel/auth

Authentication for PHP 8.5: web login, sessions, logout, route guards and API protection with ZITADEL.

## Commands

Run them from this directory.

- `composer test`: PHPUnit.
- `composer spec`: the end-to-end specs in `spec/`. They need Docker.
- `composer lint`: PHPStan (level 10, with the strict rules), Rector as a dry run and composer-unused.
- `composer format`: fix the style. `composer format:check` only checks it.

## Rules

- `src/Mcp/` is the only part that uses `mcp/sdk`. It is a `suggest` dependency.
- Public names start with `Zitadel`. Interfaces end in `Interface`.
- One class in each file (PSR-4). Each source file has one mirrored test file in `tests/`.
- PHPStan ignores, `@var` overrides and silencing casts are not allowed.
- Secrets and tokens never appear in messages, logs or dumps.
- Cookie, record and sealed value formats are shared with the Go, Rust and Node libraries. Change them together.
- `laravel/` is the package `zitadel/laravel-auth`, with its own Composer project and commands.
