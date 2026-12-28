# zitadel-auth (Python)

Authentication for Python 3.11+: web login, sessions, logout, guards, API protection, webhooks and MCP.

## Commands

Run them from this directory.

- `uv sync --all-extras`: install.
- `uv run --all-extras pytest`: the tests, including the shared vectors.
- `uv run --all-extras ruff check . && uv run --all-extras mypy`: lint and types (mypy strict).
- `uv run ruff format .`: fix the style.

## Rules

- The core uses the standard library and `cryptography` only. Frameworks and `mcp` are extras.
- The core is synchronous. ASGI integrations run it in worker threads.
- Modules, source files and test case names follow `../auth-testdata/layout.json`.
- Cookie, record, sealed value and cache key formats are shared with the other libraries. Change them together.
- Secrets and tokens never appear in messages, logs or dumps.
- No redirect is followed with a credential. Keep new network calls on the `Transport`.
