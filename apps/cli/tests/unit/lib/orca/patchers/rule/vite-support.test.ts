import { describe, expect, onTestFinished } from "vitest";

import { ZitadelError } from "@/lib/errors";
import {
  buildViteProxyOp,
  keepLegacyEntry,
  viteProxyEdit,
  viteProxyVerdict,
} from "@/lib/orca/patchers/rule/vite-support";
import { it } from "@tests/fixtures";
import { aViteApp } from "@tests/helpers/vite";
import { REMOTE_HOST, useRemoteServer } from "@tests/helpers/remote-server";
import { thrownBy } from "@tests/helpers/thrown-value";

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

/** The entry an earlier CLI wrote, marked, with the project secret on the sign-in exchange. */
const EARLIER_ENTRY = `import { defineConfig, loadEnv } from "vite";

export default defineConfig({
  server: {
    proxy: {
      "/__nextgen": /* zitadel:proxy:v4 */ {
        target: "https://zitadel.example.com",
        configure: (proxy) => {
          const secret = loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_PROJECT_SECRET;
          const bearer = \`Bearer \${secret}\`;
          proxy.on("proxyReq", (proxyReq) => proxyReq.setHeader("authorization", bearer));
        },
      },
    },
  },
});
`;

/** The unmarked entry the oldest CLI wrote, whose bearer hook reads the secret. */
const OLDEST_ENTRY = `import { defineConfig, loadEnv } from "vite";

export default defineConfig({
  server: {
    proxy: {
      "/__nextgen": {
        target: "https://zitadel.example.com",
        configure: (proxy) => {
          const secret = loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_PROJECT_SECRET;
          const bearer = \`Bearer \${secret}\`;
          proxy.on("proxyReq", (proxyReq) => proxyReq.setHeader("authorization", bearer));
        },
      },
    },
  },
});
`;

function edit(source: string | undefined): string {
  return viteProxyEdit(5173, SERVER)(source);
}

describe("viteProxyEdit", () => {
  it("adds the /__nextgen entry as a plain rewrite with no credential", () => {
    const out = edit(BARE_CONFIG);

    expect(out).toContain('"/__nextgen"');
    expect(out).toContain("zitadel:proxy:v5");
    expect(out).toContain("changeOrigin: true");
    expect(out).toContain("xfwd: true");
    expect(out).toContain("rewrite:");
    expect(out).not.toContain("ZITADEL_PROJECT_SECRET");
    expect(out).not.toContain('"authorization"');
    expect(out).not.toContain("configure");
  });

  it("names the prefix in X-Forwarded-Prefix and forwards the OAuth metadata path under it", () => {
    const out = edit(BARE_CONFIG);

    expect(out).toContain('"X-Forwarded-Prefix": "/__nextgen"');
    expect(out).toContain('"/.well-known/oauth-authorization-server/__nextgen"');
    expect(out.match(/zitadel:proxy:v5/g)).toHaveLength(2);
  });

  it("keeps the developer's own proxy entries alongside the managed one", () => {
    const out = edit(OWN_PROXY);

    expect(out).toContain('"/api": "http://localhost:4000"');
    expect(out).toContain('"/__nextgen"');
  });

  it("replaces the entry an earlier CLI wrote, marked with the secret", () => {
    const out = edit(EARLIER_ENTRY);

    expect(out).not.toContain("zitadel:proxy:v4");
    expect(out).not.toContain("ZITADEL_PROJECT_SECRET");
    expect(out).toContain("zitadel:proxy:v5");
  });

  it("replaces the unmarked entry the oldest CLI wrote", () => {
    const out = edit(OLDEST_ENTRY);

    expect(out).not.toContain("ZITADEL_PROJECT_SECRET");
    expect(out).toContain("zitadel:proxy:v5");
  });

  it("refuses a /__nextgen entry the developer wrote that reads the project secret", () => {
    const own =
      'export default defineConfig({ server: { proxy: { "/__nextgen": { target: "https://x", headers: { authorization: process.env.ZITADEL_PROJECT_SECRET } } } } });';

    const thrown = thrownBy(() => edit(own));

    expect(thrown).toMatchObject({ message: expect.stringMatching(/ZITADEL_PROJECT_SECRET/) });
  });

  it("leaves a developer's own /__nextgen entry that holds no secret alone", () => {
    const custom = `export default defineConfig({
  server: { proxy: { "/__nextgen": { target: "https://custom.example" } } },
});`;

    const out = edit(custom);

    expect(out).toContain("https://custom.example");
    expect(out.match(/zitadel:proxy:v5/g)).toHaveLength(1);
  });

  it("imports loadEnv from vite, once", () => {
    const out = edit(BARE_CONFIG);

    expect(out.match(/loadEnv/g)?.length).toBeGreaterThan(0);
    expect(out).toMatch(/import \{[^}]*loadEnv[^}]*\} from "vite"/);
    expect(edit(out).match(/import \{[^}]*loadEnv/g)).toHaveLength(1);
  });

  it("keeps a leading triple-slash directive above the new import", () => {
    const withDirective = `/// <reference types="vitest/config" />\n${BARE_CONFIG}`;

    expect(edit(withDirective).startsWith('/// <reference types="vitest/config" />\n')).toBe(true);
  });

  it("is idempotent", () => {
    const once = edit(BARE_CONFIG);

    expect(edit(once)).toBe(once);
  });

  it("keeps CRLF line endings when the config uses them", () => {
    const out = edit(BARE_CONFIG.replace(/\n/g, "\r\n"));

    expect(out).toContain("\r\n");
    expect(out.replace(/\r\n/g, "")).not.toContain("\n");
  });

  it("sets the port and strict port when the config leaves them unset", () => {
    const out = edit(BARE_CONFIG);

    expect(out).toContain("port: 5173");
    expect(out).toContain("strictPort: true");
  });

  it("moves a port still on the one the app is moving off", () => {
    const pinned = BARE_CONFIG.replace(
      "defineConfig({})",
      "defineConfig({ server: { port: 3000 } })",
    );

    expect(viteProxyEdit(5173, SERVER, 3000)(pinned)).toContain("port: 5173");
    expect(viteProxyEdit(5173, SERVER, 4000)(pinned)).toContain("port: 3000");
  });

  it.each([" , ", "\n      ,\n      "])(
    "removes an earlier entry followed by %j before its comma, leaving the config parseable",
    (separator) => {
      const spaced = EARLIER_ENTRY.replace(
        "      },\n    },",
        `      }${separator}"/api": "http://localhost:4000",\n    },`,
      );

      const out = edit(spaced);

      expect(out).not.toContain("zitadel:proxy:v4");
      expect(out).toContain('"/api": "http://localhost:4000"');
      expect(viteProxyVerdict(out)).toBe("applied");
    },
  );

  it("leaves a developer's /__nextgen entry alone when another proxy's hook holds the bearer", () => {
    const otherHook = `import { defineConfig, loadEnv } from "vite";

export default defineConfig({
  server: {
    proxy: {
      "/api": {
        target: "http://localhost:4000",
        configure: (proxy) => {
          const secret = loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_PROJECT_SECRET;
          const bearer = \`Bearer \${secret}\`;
          proxy.on("proxyReq", (proxyReq) => proxyReq.setHeader("authorization", bearer));
        },
      },
      "/__nextgen": { target: "https://custom.example" },
    },
  },
});
`;

    const out = edit(otherHook);

    expect(out).toContain('"/__nextgen": { target: "https://custom.example" }');
    expect(out).toContain('"/api"');
  });

  it("removes an earlier entry followed by a long run of comments before its comma", () => {
    const manyComments = EARLIER_ENTRY.replace(
      "      },\n    },",
      `      }${"/**/ ".repeat(5000)}\n    },`,
    );

    const out = edit(manyComments);

    expect(out).not.toContain("zitadel:proxy:v4");
    expect(viteProxyVerdict(out)).toBe("applied");
  });

  it("removes an earlier entry followed by a comment before its comma, keeping the comment", () => {
    const commented = EARLIER_ENTRY.replace(
      "      },\n    },",
      `      } /* keep me */ ,\n      "/api": "http://localhost:4000",\n    },`,
    );

    const out = edit(commented);

    expect(out).toContain("/* keep me */");
    expect(out).toContain('"/api": "http://localhost:4000"');
    expect(viteProxyVerdict(out)).toBe("applied");
  });

  it("throws E_VALIDATION when the config is missing", () => {
    const thrown = thrownBy(() => edit(undefined));

    expect(thrown).toBeInstanceOf(ZitadelError);
    expect(thrown).toMatchObject({ message: expect.stringMatching(/not found/) });
  });
});

describe("keepLegacyEntry", () => {
  it("keeps an earlier CLI's entry in place of the one the transform writes", () => {
    const out = edit(EARLIER_ENTRY);

    const kept = keepLegacyEntry(EARLIER_ENTRY, out);

    expect(kept).toContain("zitadel:proxy:v4");
    expect(kept).not.toContain("zitadel:proxy:v5");
    expect(kept).toContain("strictPort: true");
  });

  it("writes no entry into a config that had none, but keeps its port and import", () => {
    const out = edit(BARE_CONFIG);

    const kept = keepLegacyEntry(BARE_CONFIG, out);

    expect(kept).not.toContain("zitadel:proxy:v5");
    expect(kept).toContain("strictPort: true");
  });
});

describe("viteProxyVerdict", () => {
  it("reads the entry this CLI writes as applied", () => {
    expect(viteProxyVerdict(edit(BARE_CONFIG))).toBe("applied");
  });

  it("reads an entry an earlier CLI wrote as outdated", () => {
    expect(viteProxyVerdict(EARLIER_ENTRY)).toEqual({
      outdated: expect.stringContaining("older CLI"),
    });
  });

  it("reads a config with no /__nextgen entry as detached", () => {
    expect(viteProxyVerdict(BARE_CONFIG)).toBe("detached");
  });

  it("reads a written entry whose strict port was removed as detached, so repair restores it", () => {
    const unpinned = edit(BARE_CONFIG).replace(/\s*strictPort: true,?/, "");

    expect(viteProxyVerdict(unpinned)).toBe("detached");
  });

  it("reads a written entry whose loadEnv import was removed as detached", () => {
    const unimported = edit(BARE_CONFIG).replace(
      /import \{[^}]*\} from "vite";/,
      'import { defineConfig } from "vite";',
    );

    expect(viteProxyVerdict(unimported)).toBe("detached");
  });

  it("reads a developer's own entry as unknown", () => {
    const custom =
      'export default { server: { proxy: { "/__nextgen": { target: "https://x" } } } };';

    expect(viteProxyVerdict(custom)).toEqual({ unknown: expect.any(String) });
  });
});

describe("buildViteProxyOp", () => {
  it("is infrastructure wiring with a verdict of its own", () => {
    expect(buildViteProxyOp(5173, SERVER)).toMatchObject({
      kind: "edit",
      wiring: "infrastructure",
      verify: viteProxyVerdict,
    });
  });
});

describe("the generated entry, served by Vite against a remote https server", () => {
  const remote = useRemoteServer();

  it("forwards the prefix-stripped request to the remote server with no credential added", async () => {
    const config = edit(BARE_CONFIG).replace(
      "defineConfig({",
      `defineConfig({\n  // test fallback address\n`,
    );
    const app = await aViteApp(config.replace(SERVER, remote.url), {});
    onTestFinished(() => app.close());

    await fetch(`${app.origin}/__nextgen/api/v1/projects/proj_1/sessions/exchange`, {
      method: "POST",
    });

    const forwarded = remote.requests.at(-1);
    expect(forwarded?.path).toBe(`/api/v1/projects/proj_1/sessions/exchange`);
    expect(forwarded?.headers.authorization).toBeUndefined();
    expect(forwarded?.headers.host).toBe(`${REMOTE_HOST}:${new URL(remote.url).port}`);
  });
});
