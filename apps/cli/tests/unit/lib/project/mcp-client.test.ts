import { exec } from "node:child_process";
import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { promisify } from "node:util";

import { describe, expect } from "vitest";

import {
  isMcpConfig,
  MCP_HEADERS_HELPER,
  mcpEndpointOf,
  mcpServerEntry,
  upsertMcpServer,
} from "@/lib/project/mcp-client";
import { it } from "@tests/fixtures";

const execAsync = promisify(exec);

/** The endpoint of a local server, as setup configures it. */
const ENDPOINT = "http://localhost:8080/api/v1/mcp";

/** A project secret, as `.zitadel/secret` holds it. */
const PROJECT_SECRET = "sk_proj_local";

/** A configuration a developer wrote for another server, at an indent of their own. */
const ANOTHER_SERVER = `{
    "mcpServers": {
        "docs": {
            "type": "http",
            "url": "https://docs.example.com/mcp"
        }
    }
}
`;

describe("mcpEndpointOf", () => {
  it.each([
    ["http://localhost:8080", ENDPOINT],
    ["http://localhost:8080/", ENDPOINT],
    ["https://zitadel.example.com", "https://zitadel.example.com/api/v1/mcp"],
  ])("puts the endpoint of %s under the API's prefix", (server, endpoint) => {
    expect(mcpEndpointOf(server, "proj_local_01JZLOCALPROJECT000000000", undefined)).toBe(endpoint);
  });

  it.each(["eu1", "us1"])(
    "names the own endpoint of a project created in %s, which the cell serves",
    (cell) => {
      const projectId = `proj_${cell}_01JZCELLPROJECT0000000000`;

      expect(mcpEndpointOf("https://zitadel.example.com", projectId, cell)).toBe(
        `https://zitadel.example.com/api/v1/projects/${projectId}/mcp`,
      );
    },
  );

  it.each(["proj_eu1_01JZCELLPROJECT0000000000", "proj_01JZBEFORECELLS0000000000"])(
    "keeps the shared endpoint for %s, created without a residency",
    (projectId) => {
      expect(mcpEndpointOf("http://localhost:8080", projectId, undefined)).toBe(ENDPOINT);
    },
  );

  it.each(["mock", "file:///tmp/server"])("finds no endpoint on %s", (server) => {
    expect(mcpEndpointOf(server, "proj_us1_01JZCELLPROJECT0000000000", "us1")).toBeUndefined();
  });
});

describe("upsertMcpServer", () => {
  describe("without a configuration", () => {
    it("writes one that names the endpoint", () => {
      const out = upsertMcpServer(undefined, ENDPOINT);

      expect(JSON.parse(out)).toEqual({ mcpServers: { zitadel: mcpServerEntry(ENDPOINT) } });
    });

    it("writes the project secret as a reference, never as a value", () => {
      const out = upsertMcpServer(undefined, ENDPOINT);

      expect(JSON.parse(out).mcpServers.zitadel.headers).toEqual({
        Authorization: "Bearer ${ZITADEL_PROJECT_SECRET:-}",
      });
    });
  });

  describe("with a configuration that names other servers", () => {
    it("adds the endpoint beside them", () => {
      const out = upsertMcpServer(ANOTHER_SERVER, ENDPOINT);

      expect(Object.keys(JSON.parse(out).mcpServers)).toEqual(["docs", "zitadel"]);
    });

    it("keeps their entries and adds its own at the developer's indent", () => {
      const out = upsertMcpServer(ANOTHER_SERVER, ENDPOINT);

      expect(out).toContain(
        '        "docs": {\n            "type": "http",\n            "url": "https://docs.example.com/mcp"\n        },\n        "zitadel": {\n            "type": "http",',
      );
    });
  });

  it.each([
    [
      "names a zitadel server",
      '{"mcpServers":{"zitadel":{"type":"http","url":"https://elsewhere"}}}',
    ],
    ["is not JSON", "{ // a comment\n}"],
    ["is an array", "[]"],
    ["holds mcpServers that are no object", '{"mcpServers":[]}'],
  ])("leaves a configuration that %s as it is", (_, source) => {
    expect(upsertMcpServer(source, ENDPOINT)).toBe(source);
  });

  it("changes nothing on a second run", () => {
    const first = upsertMcpServer(undefined, ENDPOINT);

    expect(upsertMcpServer(first, ENDPOINT)).toBe(first);
  });
});

describe("isMcpConfig", () => {
  it.each([
    ["is absent", undefined],
    ["is empty", "\n"],
    ["names no servers", "{}"],
    ["names other servers", ANOTHER_SERVER],
  ])("reads a configuration that %s", (_, source) => {
    expect(isMcpConfig(source)).toBe(true);
  });

  it.each([
    ["is not JSON", "{ // a comment\n}"],
    ["is cut short", "[1,2"],
    ["is an array", "[]"],
    ["holds mcpServers that are no object", '{"mcpServers":[]}'],
  ])("does not read one that %s", (_, source) => {
    expect(isMcpConfig(source)).toBe(false);
  });
});

describe("MCP_HEADERS_HELPER", () => {
  it("prints the project secret as the bearer a client sends", async ({ dir }) => {
    await mkdir(join(dir, ".zitadel"));
    await writeFile(
      join(dir, ".zitadel/secret"),
      JSON.stringify({ project_id: "proj_1", project_secret: PROJECT_SECRET }),
    );

    const { stdout } = await execAsync(MCP_HEADERS_HELPER, { cwd: dir });

    expect(JSON.parse(stdout)).toEqual({ Authorization: `Bearer ${PROJECT_SECRET}` });
  });
});
