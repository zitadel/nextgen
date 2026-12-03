---
"@zitadel/server": minor
---

The MCP endpoint (`/api/v1/mcp`) serves an Agent Skill through MCP's Skills extension (`io.modelcontextprotocol/skills`): `zitadel-project`, for an agent that holds only the endpoint's tools. It says how to find out which project and person a connection acts as, find out why a user could not sign in from the project's events, publish configuration as a release, invite a person and register an application. The skill ships in the server's binary, and no project can add one. Clients that read the extension, such as Claude Code and VS Code, list it with the server's tools.
