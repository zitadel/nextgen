import { describe, expect, it } from "vitest";

import { ZitadelError } from "@/lib/errors";
import { thrownBy } from "@tests/helpers/thrown-value";
import {
  buildViteProxyFileOps,
  buildViteProxyOp,
  viteProxyEdit,
} from "@/lib/orca/patchers/rule/vite-support";

const SERVER = "https://zitadel.example.com";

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
    const out = viteProxyEdit(5173, SERVER)(BARE_CONFIG);

    expect(out).toContain('import { zitadelProxy } from "./zitadel.js";');
    expect(out).toMatch(/proxy: zitadelProxy\(/);
  });

  it("keeps the app's own proxy entries alongside the managed ones", () => {
    const out = viteProxyEdit(5173, SERVER)(OWN_PROXY);

    expect(out).toMatch(/\.\.\.zitadelProxy\(/);
    expect(out).toContain('"/api": "http://localhost:4000"');
  });

  it("removes the inline proxy entry an earlier setup wrote into the config", () => {
    const out = viteProxyEdit(5173, SERVER)(INLINE_ENTRY);

    expect(out).not.toContain("zitadel:proxy:v4");
    expect(out).toMatch(/proxy: zitadelProxy\(/);
  });

  it("reuses the config's own loadEnv import, so an import an earlier CLI left stays in use", () => {
    const ownImport = `import { defineConfig, loadEnv } from "vite";\n\nexport default defineConfig({});\n`;

    const out = viteProxyEdit(5173, SERVER)(ownImport);

    expect(out).toMatch(/proxy: zitadelProxy\(loadEnv\("development"/);
    expect(out).not.toContain("zitadelLoadEnv");
  });

  it("keeps a leading triple-slash directive above the new import", () => {
    const withDirective = `/// <reference types="vitest/config" />\n${BARE_CONFIG}`;

    const out = viteProxyEdit(5173, SERVER)(withDirective);

    expect(out.startsWith('/// <reference types="vitest/config" />\n')).toBe(true);
    expect(out).toContain('import { zitadelProxy } from "./zitadel.js";');
  });

  it("cuts the unmarked entry the oldest CLI wrote, and reuses its loadEnv import", () => {
    const legacy = `import { defineConfig, loadEnv } from "vite";

export default defineConfig({
  server: {
    proxy: {
      "/__nextgen": {
        target: "https://zitadel.example.com",
        configure: (proxy) => {
          const secret = loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_PROJECT_SECRET;
          if (!secret) {
            throw new Error("ZITADEL_PROJECT_SECRET is not set; add it to .env.local (zitadel setup writes it).");
          }
          const bearer = \`Bearer \${secret}\`;
          proxy.on("proxyReq", (proxyReq) => {
            proxyReq.setHeader("authorization", bearer);
          });
        },
      },
    },
  },
});
`;

    const out = viteProxyEdit(5173, SERVER)(legacy);

    expect(out).not.toContain("const bearer");
    expect(out).toMatch(/proxy: zitadelProxy\(loadEnv\("development"/);
    expect(out).not.toContain("zitadelLoadEnv");
  });

  it("is idempotent", () => {
    const once = viteProxyEdit(5173, SERVER)(BARE_CONFIG);

    expect(viteProxyEdit(5173, SERVER)(once)).toBe(once);
  });

  it("keeps the proxy valid when server.proxy is written as a shorthand property", () => {
    const shorthand = `const proxy = {};\n\nexport default defineConfig({\n  server: { proxy },\n});\n`;

    const out = viteProxyEdit(5173, SERVER)(shorthand);

    expect(out).toMatch(/proxy: \{ \.\.\.zitadelProxy\(/);
  });

  it("keeps a commented proxy value valid", () => {
    const commented = `import { defineConfig } from "vite";\n\nexport default defineConfig({\n  server: {\n    proxy: /* keep */ {\n      "/api": "http://localhost:4000",\n    },\n  },\n});\n`;

    const out = viteProxyEdit(5173, SERVER)(commented);

    expect(out).toContain("proxy: /* keep */ {");
    expect(out).toMatch(/\.\.\.zitadelProxy\(/);
    expect(out.match(/proxy:/g)).toHaveLength(1);
  });

  it("keeps a parenthesised proxy value valid", () => {
    const parenthesised = `import { defineConfig } from "vite";\n\nexport default defineConfig({\n  server: {\n    proxy: ({\n      "/api": "http://localhost:4000",\n    }),\n  },\n});\n`;

    const out = viteProxyEdit(5173, SERVER)(parenthesised);

    expect(out).toMatch(/\.\.\.zitadelProxy\(/);
    expect(out.match(/proxy:/g)).toHaveLength(1);
  });

  it("leaves the app's own loadEnv import alone and imports Vite's under another name", () => {
    const ownLoadEnv = `import { loadEnv } from "./env";\nimport { defineConfig } from "vite";\n\nexport default defineConfig({});\n`;

    const out = viteProxyEdit(5173, SERVER)(ownLoadEnv);

    expect(out).toContain('import { loadEnv } from "./env";');
    expect(out).toMatch(/loadEnv as zitadelLoadEnv/);
  });

  it("keeps CRLF line endings when the config uses them", () => {
    const crlf = BARE_CONFIG.replace(/\n/g, "\r\n");

    const out = viteProxyEdit(5173, SERVER)(crlf);

    expect(out).toContain("\r\n");
    expect(out.replace(/\r\n/g, "")).not.toContain("\n");
  });

  it("moves a port still on the one the app is moving off", () => {
    const onPreviousPort = `import { defineConfig } from "vite";\n\nexport default defineConfig({\n  server: {\n    port: 5174,\n  },\n});\n`;

    expect(viteProxyEdit(5173, SERVER, 5174)(onPreviousPort)).toMatch(/port: 5173/);
  });

  it("keeps a port the app is not moving off", () => {
    const ownPort = `import { defineConfig } from "vite";\n\nexport default defineConfig({\n  server: {\n    port: 4000,\n  },\n});\n`;

    expect(viteProxyEdit(5173, SERVER, 5174)(ownPort)).toMatch(/port: 4000/);
  });

  it("keeps a strict port the app already set", () => {
    const strict = `import { defineConfig } from "vite";\n\nexport default defineConfig({\n  server: {\n    strictPort: false,\n  },\n});\n`;

    expect(viteProxyEdit(5173, SERVER)(strict)).toMatch(/strictPort: false/);
  });

  it("refuses a Vite config written as a function, naming what to write instead", () => {
    const asFunction = `import { defineConfig } from "vite";\n\nexport default defineConfig(() => ({\n  server: {},\n}));\n`;

    const thrown = thrownBy(() => viteProxyEdit(5173, SERVER)(asFunction));

    expect(thrown).toBeInstanceOf(ZitadelError);
    expect(thrown).toMatchObject({ message: expect.stringMatching(/Could not locate/) });
  });

  it("throws when the config is missing", () => {
    const thrown = thrownBy(() => viteProxyEdit(5173, SERVER)(undefined));

    expect(thrown).toBeInstanceOf(ZitadelError);
    expect(thrown).toMatchObject({ message: expect.stringMatching(/not found/) });
  });
});

describe("buildViteProxyFileOps", () => {
  it("copies zitadel.js and its declaration into the project root", () => {
    const paths = buildViteProxyFileOps().map((op) => ("path" in op ? op.path : undefined));

    expect(paths).toEqual(["zitadel.js", "zitadel.d.ts"]);
  });

  it("makes each copy a managed file the doctor verifies as infrastructure", () => {
    for (const op of buildViteProxyFileOps()) {
      expect(op).toMatchObject({ kind: "edit", managed: true, wiring: "infrastructure" });
    }
  });
});

describe("buildViteProxyOp", () => {
  it("wires the config as infrastructure", () => {
    expect(buildViteProxyOp(5173, SERVER)).toMatchObject({
      kind: "edit",
      wiring: "infrastructure",
    });
  });
  it("passes the setup address to the proxy as the fallback", () => {
    expect(viteProxyEdit(5173, SERVER)(BARE_CONFIG)).toContain(`"${SERVER}"`);
  });

  it("refuses a config whose own /__nextgen entry reads the project secret", () => {
    const unmarked = INLINE_ENTRY.replace("/* zitadel:proxy:v4 */ ", "").replace(
      'target: "https://zitadel.example.com",',
      'target: "https://zitadel.example.com",\n        headers: { authorization: process.env.ZITADEL_PROJECT_SECRET },',
    );

    const thrown = thrownBy(() => viteProxyEdit(5173, SERVER)(unmarked));

    expect(thrown).toBeInstanceOf(ZitadelError);
    expect(thrown).toMatchObject({
      message: expect.stringMatching(/has its own \/__nextgen proxy/),
    });
  });
});
