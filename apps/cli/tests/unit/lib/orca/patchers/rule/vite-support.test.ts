import { describe, expect, it } from "vitest";

import { ManagedFile } from "@/lib/orca/managed-file";
import {
  buildViteProxyFileOps,
  VITE_PROXY_TYPES_FILE,
  buildViteProxyOp,
  VITE_PROXY_FILE,
  viteProxyEdit,
  viteProxyFileContents,
} from "@/lib/orca/patchers/rule/vite-support";
import { EXCHANGE_PATH_CHECK } from "@/lib/orca/patchers/rule/proxy-credential-policy";
import { BARE_VITE_CONFIG } from "@tests/helpers/vite-config";

/** The server the configs below were set up against, as `zitadel.json` names it. */
const SERVER = "https://zitadel.example.com";

const edit = viteProxyEdit(5173);

/** A config that already carries a user's own proxy entry, which the managed proxy must not replace. */
const OWN_PROXY = `import { defineConfig } from "vite";

export default defineConfig({
  server: {
    proxy: {
      "/api": "http://localhost:4000",
    },
  },
});
`;

/** An entry the CLI wrote into the config before the proxy moved to its own file, with its marker. */
const MARKED_INLINE_ENTRY = `import { defineConfig } from "vite";

export default defineConfig({
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      "/__nextgen": /* zitadel:proxy:v4 */ {
        target: "${SERVER}",
        changeOrigin: true,
        xfwd: true,
        configure: (proxy) => {
          proxy.on("proxyReq", () => {});
        },
      },
    },
  },
});
`;

describe("viteProxyFileContents", () => {
  const file = viteProxyFileContents(SERVER);

  it("carries the managed-file marker so the doctor knows the CLI owns it", () => {
    expect(file.startsWith(ManagedFile.MARKER)).toBe(true);
  });

  it("exports zitadelProxy, keyed by the app's proxy path and its OAuth metadata path", () => {
    expect(file).toContain("export function zitadelProxy()");
    expect(file).toContain('"/__nextgen": {');
    expect(file).toContain('"/.well-known/oauth-authorization-server/__nextgen": {');
  });

  it("reads the project secret from .env through Vite's loadEnv, never from a file of its own", () => {
    expect(file).toContain('import { loadEnv } from "vite";');
    expect(file).toContain(
      'loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_PROJECT_SECRET',
    );
    expect(file).not.toContain("readFileSync");
  });

  it("falls back to the server setup ran against when ZITADEL_URL is unset", () => {
    expect(file).toContain(`|| ${JSON.stringify(SERVER)})`);
  });

  it("attaches the project secret to the session exchange only", () => {
    expect(file).toContain(EXCHANGE_PATH_CHECK);
    expect(file).toContain('proxyReq.method === "POST"');
  });

  it("sets the forwarded prefix and login path on every request, replacing the browser's", () => {
    expect(file).toContain('proxyReq.setHeader("x-forwarded-prefix", "/__nextgen");');
    expect(file).toContain('proxyReq.setHeader("x-zitadel-login-path", "/login");');
  });

  it("answers an OAuth path that is not the app's own issuer with a 404", () => {
    expect(file).toContain("const refused = named && !own;");
    expect(file).toContain("res.statusCode = 404;");
  });

  it("marks the OAuth routing version so a later setup can tell it apart", () => {
    expect(file).toContain("/* zitadel:proxy:v5 */");
  });
});

describe("viteProxyEdit", () => {
  it("imports zitadelProxy from the proxy file and spreads it into server.proxy", () => {
    const out = edit(BARE_VITE_CONFIG);

    expect(out).toContain(`import { zitadelProxy } from "./${VITE_PROXY_FILE}";`);
    expect(out).toContain("proxy: zitadelProxy()");
  });

  it("keeps the proxy entries of the app's own config, which win over the managed ones", () => {
    const out = edit(OWN_PROXY);

    expect(out).toContain("...zitadelProxy(), ...{");
    expect(out).toContain('"/api": "http://localhost:4000"');
  });

  it("binds the exact port and fails rather than drifting to another one", () => {
    const out = edit(BARE_VITE_CONFIG);

    expect(out).toContain("port: 5173");
    expect(out).toContain("strictPort: true");
  });

  it("moves a port still on the one the app is moving off", () => {
    const config = "export default defineConfig({ server: { port: 5173 } });";

    expect(viteProxyEdit(5180, 5173)(config)).toContain("port: 5180");
  });

  it("keeps a port the app is not moving off", () => {
    const config = "export default defineConfig({ server: { port: 4000 } });";

    expect(viteProxyEdit(5180, 5173)(config)).toContain("port: 4000");
  });

  it("keeps the user's plugins", () => {
    const out = edit("export default defineConfig({ plugins: [react()] });");

    expect(out).toContain("plugins: [react()]");
  });

  it("removes the marked inline entry an earlier setup wrote, leaving the spread in its place", () => {
    const out = edit(MARKED_INLINE_ENTRY);

    expect(out).not.toContain("zitadel:proxy:v4");
    expect(out).not.toContain("/__nextgen");
    expect(out).toContain("proxy: zitadelProxy()");
  });

  it("leaves a hand-written /__nextgen entry alone", () => {
    const handWritten = OWN_PROXY.replace(
      '"/api": "http://localhost:4000"',
      '"/__nextgen": { target: "https://example.com" }',
    );
    const out = edit(handWritten);

    expect(out).toContain('"/__nextgen": { target: "https://example.com" }');
  });

  it("refuses a hand-written proxy that forwards the project secret without the exchange guard", () => {
    const unguarded = `export default defineConfig({
  server: {
    proxy: {
      "/__nextgen": {
        target: "${SERVER}",
        configure: (proxy) => {
          proxy.on("proxyReq", (req) => req.setHeader("authorization", \`Bearer \${process.env.ZITADEL_PROJECT_SECRET}\`));
        },
      },
    },
  },
});
`;

    expect(() => edit(unguarded)).toThrow();
  });

  it("throws when the config is missing", () => {
    expect(() => edit(undefined)).toThrowError(/not found/);
  });

  it("is idempotent: running it over its own output changes nothing", () => {
    const once = edit(BARE_VITE_CONFIG);

    expect(edit(once)).toBe(once);
  });

  it("is idempotent over a config that already spreads the proxy", () => {
    const once = edit(OWN_PROXY);

    expect(edit(once)).toBe(once);
  });
});

describe("buildViteProxyFileOps", () => {
  it("writes the proxy file, which the CLI owns, beside the Vite config", () => {
    expect(buildViteProxyFileOps(SERVER)[0]).toEqual({
      kind: "write",
      path: VITE_PROXY_FILE,
      contents: viteProxyFileContents(SERVER),
    });
  });

  it("writes the declaration that types the proxy file for a TypeScript config", () => {
    expect(buildViteProxyFileOps(SERVER)[1]).toEqual({
      kind: "write",
      path: VITE_PROXY_TYPES_FILE,
      contents: expect.stringContaining(
        "export declare function zitadelProxy(): Record<string, ProxyOptions>;",
      ),
    });
  });
});

describe("buildViteProxyOp", () => {
  it("edits the Vite config as infrastructure the doctor's managed-files check owns", () => {
    const op = buildViteProxyOp(5173);

    expect(op).toMatchObject({ kind: "edit", wiring: "infrastructure" });
    expect(op).not.toHaveProperty("verify");
  });
});
