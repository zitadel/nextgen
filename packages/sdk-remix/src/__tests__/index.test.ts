import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, expectTypeOf, it } from "vitest";

import * as client from "../client";
import * as index from "../index";
import * as server from "../server";
import type {
  ZitadelAuthResult,
  ZitadelAuthState,
  ZitadelAuthSession,
  ZitadelUnauthState,
} from "../types";

// The package ships only what its build emits, so an `exports` target the build
// misses breaks every consumer that imports it. `test` runs after `build`.
describe("package manifest", () => {
  const packageRoot = resolve(import.meta.dirname, "../..");
  const manifest = JSON.parse(readFileSync(resolve(packageRoot, "package.json"), "utf8")) as {
    main?: string;
    module?: string;
    types?: string;
    exports: unknown;
    peerDependencies: Record<string, string>;
  };

  function targets(value: unknown): string[] {
    if (typeof value === "string") {
      return value.startsWith("./") ? [value] : [];
    }
    if (value && typeof value === "object") {
      return Object.values(value).flatMap(targets);
    }
    return [];
  }

  it("ships every exports target in dist", () => {
    const declared = targets([manifest.exports, manifest.main, manifest.module, manifest.types]);
    expect(declared.length).toBeGreaterThan(0);
    expect(declared.filter((file) => !existsSync(resolve(packageRoot, file)))).toEqual([]);
  });

  it("declares its supported peer ranges", () => {
    expect(manifest.peerDependencies).toEqual({
      remix: "^3.5.0",
    });
  });
});

/**
 * The root, `/client` and `/server` entries export no widget, because `sdk-remix` has no UI SDK
 * to re-export from `/components`. If an entry here ever exports a widget wrapper, it needs the
 * same "wrapper config parity" checks, so this fails until they are added.
 */
describe("wrapper config parity", () => {
  it("exports no <zitadel-login>, <zitadel-session> or <zitadel-logout> wrapper", () => {
    const wrappers = Object.entries({ index, client, server }).flatMap(([entry, exports]) =>
      Object.keys(exports)
        .filter((name) => /^Zitadel(Login|Session|Logout)/.test(name))
        .map((name) => `${entry}:${name}`),
    );
    expect(wrappers).toEqual([]);
  });
});

describe("index entry", () => {
  it("exports the session and user hooks", () => {
    expect(typeof index.useSession).toBe("function");
    expect(typeof index.useUser).toBe("function");
  });

  // The helpers live on the server entry, so their types are checked there.
  it("exports the types its helpers answer with", () => {
    expectTypeOf(server.getAuth).returns.toEqualTypeOf<ZitadelAuthResult>();
    expectTypeOf<ZitadelAuthState["session"]>().toEqualTypeOf<ZitadelAuthSession>();
    expectTypeOf<ZitadelUnauthState["session"]>().toEqualTypeOf<null>();
  });
});
