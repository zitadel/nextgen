# zitadel-auth (Python)

Authentication for Python 3.11+: web login, sessions, logout, guards, API protection, webhooks and MCP.

## Commands

Run them from this directory.

- `uv sync --all-extras`: install.
- `uv run --all-extras pytest`: the tests.
- `uv run --all-extras ruff check . && uv run --all-extras mypy`: lint and types (mypy strict).
- `uv run ruff format .`: fix the style.

## Rules

- The core uses the standard library and `cryptography` only. Frameworks and `mcp` are extras.
- The core is synchronous. ASGI integrations run it in worker threads.
- Cookie, record, sealed value and cache key formats are shared with the other libraries. Change them together.
- Secrets and tokens never appear in messages, logs or dumps.
- No redirect is followed with a credential. Keep new network calls on the `Transport`.

## Dev container

- `turbo run lint build test --filter=@zitadel/auth-python` runs the `make` targets of those names in `.devcontainer/`, as CI does; it needs Docker.
- Add a new check to a `make` target and a new tool to `.devcontainer/`, never to a workflow.
