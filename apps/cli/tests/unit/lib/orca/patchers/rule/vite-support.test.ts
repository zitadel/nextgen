import { describe, expect, it } from "vitest";

import {
  buildViteProxyFileOps,
  buildViteProxyOp,
  viteProxyEdit,
} from "@/lib/orca/patchers/rule/vite-support";

const BARE_CONFIG = 'import { defineConfig } from "vite";\n\nexport default defineConfig({});\n';

const OWN_PROXY = `import { defineConfig } from "vite";

export default defineConfig({
  server: {
    proxy: {
      "/api": "http://localhost:4000",
    },
  },
});
`;

const INLINE_ENTRY = `import { defineConfig } from "vite";

export default defineConfig({
  server: {
    proxy: {
      "/__nextgen": /* zitadel:proxy:v4 */ {
        target: "https://zitadel.example.com",
      },
    },
  },
});
`;

describe("viteProxyEdit", () => {
  it("imports zitadelProxy from zitadel.js and spreads it into server.proxy", () => {
    const out = viteProxyEdit(5173)(BARE_CONFIG);

    expect(out).toContain('import { zitadelProxy } from "./zitadel.js";');
    expect(out).toMatch(/proxy: zitadelProxy\(/);
  });

  it("keeps the app's own proxy entries alongside the managed ones", () => {
    const out = viteProxyEdit(5173)(OWN_PROXY);

    expect(out).toContain('...zitadelProxy(loadEnv("development", process.cwd(), "ZITADEL_"))');
    expect(out).toContain('"/api": "http://localhost:4000"');
  });

  it("removes the inline proxy entry an earlier setup wrote into the config", () => {
    const out = viteProxyEdit(5173)(INLINE_ENTRY);

    expect(out).not.toContain("zitadel:proxy:v4");
    expect(out).toContain('proxy: zitadelProxy(loadEnv("development", process.cwd(), "ZITADEL_"))');
  });

  it("is idempotent", () => {
    const once = viteProxyEdit(5173)(BARE_CONFIG);

    expect(viteProxyEdit(5173)(once)).toBe(once);
  });

  it("throws when the config is missing", () => {
    expect(() => viteProxyEdit(5173)(undefined)).toThrowError(/not found/);
  });
});

describe("buildViteProxyFileOps", () => {
  it("copies zitadel.js and its declaration into the project root", () => {
    const paths = buildViteProxyFileOps().map((op) => ("path" in op ? op.path : undefined));

    expect(paths).toEqual(["zitadel.js", "zitadel.d.ts"]);
  });
});

describe("buildViteProxyOp", () => {
  it("wires the config as infrastructure", () => {
    expect(buildViteProxyOp(5173)).toMatchObject({ kind: "edit", wiring: "infrastructure" });
  });
});
