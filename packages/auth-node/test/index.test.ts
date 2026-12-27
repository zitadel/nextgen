import { ZitadelSealer } from "../src/credential/credential.ts";
import { ZitadelMemoryStore, ZitadelStoredSession } from "../src/session/sources.ts";
import { ZitadelAuth } from "../src/auth.ts";
import { ZitadelFakeIssuer } from "../src/testkit/issuer.ts";
import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import ts from "typescript";

import { ZitadelErrorCode } from "../src/failure/failure.ts";
import manifest from "../package.json" with { type: "json" };
import surface from "../public-api.json" with { type: "json" };

const at = (path: string) => fileURLToPath(new URL(`../${path}`, import.meta.url));

function exported(files: readonly string[]): readonly (readonly string[])[] {
  const program = ts.createProgram(files.map(at), {
    noEmit: true,
    allowImportingTsExtensions: true,
    module: ts.ModuleKind.NodeNext,
    moduleResolution: ts.ModuleResolutionKind.NodeNext,
    target: ts.ScriptTarget.ESNext,
  });
  const checker = program.getTypeChecker();
  return files.map((file) => {
    const symbol = checker.getSymbolAtLocation(program.getSourceFile(at(file)) as ts.SourceFile);
    return checker
      .getExportsOfModule(symbol as ts.Symbol)
      .map((found) => found.name)
      .sort();
  });
}

describe("the public names", () => {
  const entries = Object.entries(surface.entries);

  it("has one entry for each export of the package", () => {
    expect(Object.keys(surface.entries)).toEqual(Object.keys(manifest.exports));
  });

  it("lists each name of each entry", () => {
    const names = exported(entries.map(([, entry]) => entry.source));
    expect(Object.fromEntries(entries.map(([key, entry]) => [key, entry.extras]))).toEqual(
      Object.fromEntries(entries.map(([key], index) => [key, names[index]])),
    );
  }, 30_000);

  it("starts each type and class with Zitadel", () => {
    const names = entries.flatMap(([, entry]) => entry.extras);
    expect(names.filter((name) => /^[A-Z]/.test(name) && !name.startsWith("Zitadel"))).toEqual([]);
  });
});

describe("the names that all libraries share", () => {
  const { shared } = JSON.parse(readFileSync(at("../auth-testdata/parity.json"), "utf8")) as {
    shared: {
      errorCodes: string[];
      environment: string[];
      settings: string[];
      routes: Record<string, string>;
      cookies: Record<string, string>;
      cacheKeys: string[];
    };
  };
  const source = (readdirSync(at("src"), { recursive: true }) as string[])
    .filter((name) => name.endsWith(".ts"))
    .map((name) => readFileSync(at(`src/${name}`), "utf8"))
    .join("\n");

  it("has the same error codes", () => {
    expect(Object.values(ZitadelErrorCode).sort()).toEqual([...shared.errorCodes].sort());
  });

  it("reads the same variables", () => {
    for (const name of shared.environment) {
      expect(source).toContain(`"${name}"`);
    }
  });

  it("has the same settings", () => {
    const config = readFileSync(at("src/config/config.ts"), "utf8");
    const options = readFileSync(at("src/options.ts"), "utf8");
    // A duration names its unit in Node.
    const unit: Readonly<Record<string, string>> = {
      leeway: "leewaySeconds",
      timeout: "timeoutMs",
      proxyTimeout: "proxyTimeoutMs",
    };
    for (const name of shared.settings) {
      expect(config + options).toContain(` ${unit[name] ?? name}?:`.replace("?:", ""));
    }
  });

  it.each([
    ["login", "GET", 302],
    ["callback", "GET", 400],
    ["logout", "POST", 303],
    ["logoutReturn", "GET", 400],
    ["backChannelLogout", "POST", 400],
  ])("serves the route %s", async (name, method, status) => {
    const issuer = await ZitadelFakeIssuer.create();
    const sessionSource = new ZitadelStoredSession({
      store: new ZitadelMemoryStore(),
      sealer: new ZitadelSealer(issuer.config().secrets ?? []),
      lifetime: { idleSeconds: 3600, maxSeconds: 3600 },
      clock: issuer.clock,
    });
    const auth = new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      sessionSource,
    });
    const address = `https://app.example.com${shared.routes[name]}`;
    const response = await auth.routes()(new Request(address, { method }));
    expect(response.status).toBe(status);
  });

  it("serves the hosted proxy under the same path", () => {
    expect(source).toContain(`"${shared.routes.hostedProxy}"`);
  });

  it("splits the session cookie in the same way", () => {
    expect(source).toContain("4000");
  });

  it("names the cookies the same", () => {
    for (const name of ["session", "attempt", "logoutState"]) {
      const cookie = (shared.cookies[name] as string).replace("__Host-", "");
      expect(source).toContain(`"${cookie.replace("zitadel-", "")}"`);
    }
  });

  it("uses the same cache keys", () => {
    for (const prefix of shared.cacheKeys) {
      expect(source).toContain(prefix);
    }
  });
});

describe("the node section of parity.json", () => {
  it("lists the public names by area", () => {
    const { node } = JSON.parse(readFileSync(at("../auth-testdata/parity.json"), "utf8")) as {
      readonly node: Readonly<Record<string, readonly string[]>>;
    };
    const areas = Object.entries(surface.entries).map(
      ([key, entry]) => [key === "." ? "auth" : key.slice(2), entry.extras] as const,
    );
    expect(node).toEqual(Object.fromEntries(areas));
  });
});

describe("the guides", () => {
  const headings = (file: string) =>
    [
      ...readFileSync(at(file), "utf8")
        .replaceAll(/```[\s\S]*?```/g, "")
        .matchAll(/^## (.+)$/gm),
    ].map((found) => found[1]);

  it("README.md has the sections of all libraries", () => {
    expect(headings("README.md")).toEqual([
      "Install",
      "Quick start",
      "Login",
      "Protect routes",
      "Protect an API",
      "Protect an MCP server",
      "Sessions and logout",
      "Hosted login",
      "Permissions",
      "Configuration",
      "Testing",
      "Examples",
      "License",
    ]);
  });

  it("SKILL.md has the sections of all libraries", () => {
    expect(headings("SKILL.md")).toEqual([
      "Rules",
      "Getting started",
      "Login",
      "Protect routes",
      "Protect an API",
      "Protect an MCP server",
      "Sessions and logout",
      "Hosted login",
      "Permissions",
      "Errors",
      "Testing",
    ]);
  });

  it("SKILL.md has no deeper headings, as in the other libraries", () => {
    expect(readFileSync(at("SKILL.md"), "utf8")).not.toMatch(/^###/m);
  });

  it("README.md names each setting that the library reads", () => {
    const readme = readFileSync(at("README.md"), "utf8");
    const read = readFileSync(at("src/config/config.ts"), "utf8").match(/ZITADEL_[A-Z_]+/g) ?? [];
    const options =
      readFileSync(at("src/options.ts"), "utf8").match(/(?<=readonly )\w+(?=\??:)/g) ?? [];
    const missing = [...read.filter((name) => name !== "ZITADEL_"), ...options].filter(
      (name) => !readme.includes(`\`${name}\``),
    );
    expect(missing).toEqual([]);
  });
});
