# Zitadel.Auth

Authentication for .NET 10: web login, sessions, logout, route guards and API protection with ZITADEL.

## Commands

Run them from this directory.

- `dotnet test --project tests/Zitadel.Auth.Tests`: the tests and shared vectors.
- `make spec`: the end-to-end specs in `spec/`, against the mock server in Docker.
- `dotnet build Zitadel.Auth.slnx -warnaserror`: the library and the examples.
- `dotnet format Zitadel.Auth.slnx`: fix the style. `--verify-no-changes` only checks it.

## Rules

- `src/Zitadel.Auth` has no NuGet dependency. Only `src/Zitadel.Auth.Mcp` uses the MCP SDK.
- `src/Zitadel.Auth.AspNetCore` does not reference it; the ASP.NET Core MCP adapter is its own package.
- Cryptography is what .NET has. Anything else is plugged in through `IZitadelAlgorithm` and `IZitadelSigner`.
- Public names start with `Zitadel`; they are listed in `../auth-testdata/parity.json`.
- Every vector case that a test runs is recorded with `Ran`; the parity check fails on a missing one.
- Secrets and tokens never appear in messages, logs or dumps.
- Cookie, record and sealed value formats are shared with the other libraries. Change them together.
