# Examples

Each example is a separate Composer project that uses this package from a local path, so it is not released yet. Copy the `.env.example` of an example to `.env` before you run it, and keep secrets out of the repository.

| Example | What it shows |
| --- | --- |
| [api](api/README.md) | An API that accepts access tokens of ZITADEL and checks scopes and roles |
| [hosted](hosted/README.md) | A web application with the hosted login, on your own login page |
| [mcp](mcp/README.md) | A to-do MCP server where OpenFGA decides through AuthZEN who can add and delete |
| [web](web/README.md) | A web application with login, a profile page, an admin page and logout |

The framework packages have their own examples: [Laravel](../laravel/examples/web/README.md) and [Symfony](../symfony/examples/web/README.md).
