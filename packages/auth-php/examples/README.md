# Examples

Each example is a separate Composer project that uses this package from a local path, so it is not released yet. Copy the `.env.example` of an example to `.env` before you run it, and keep secrets out of the repository.

| Example | Port | What it shows |
| --- | --- | --- |
| [web](web/README.md) | 3000 | A web application with login, a signed-in page, bearer APIs with a scope and a role, and an MCP server |
| [api](api/README.md) | 3001 | An API that accepts access tokens of ZITADEL and checks the role `admin` |
| [mcp](mcp/README.md) | 3002 | A to-do MCP server where the token scopes decide who can list, add and delete |
| [hosted](hosted/README.md) | 3000 | A web application with the hosted login, on your own login page |

The examples use the library's default dialect, which is the one for the next version of ZITADEL. To use ZITADEL v4.2.0, which is the version this was tested with, pass the V4 dialect as shown in the "Use ZITADEL v4" section of each example's README.

The web example starts a mock login server with `make serve`, and the API example takes its tokens from that mock. The hosted example needs a real ZITADEL server of the next version.

The framework packages have their own examples: [Laravel](../laravel/examples/web/README.md) and [Symfony](../symfony/examples/web/README.md).
