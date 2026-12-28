# mcp

The to-do demo as an MCP server at http://localhost:3002/mcp, with the official MCP Swift SDK and Hummingbird.
The mock server logs the callers in, and OpenFGA decides through AuthZEN who can add and delete.

`make demo` walks you through it, `make check` runs it and `make serve` only starts the servers. They need Docker.
The [demo](../../../auth-testdata/demo/README.md) has the story.
