import type { ZitadelConfig as ApiConfig, ZitadelProject as ApiProject } from "@zitadel/api/config";
import { describe, expect, expectTypeOf, it } from "vitest";

import {
  configureZitadel,
  flagAttr,
  getApi,
  getZitadelConfig,
  proxyPathAttr,
  type ZitadelConfig,
  type ZitadelProject,
} from "../config.js";

// configureZitadel() is write-once for this file, so this file configures one project, once.
const before = getZitadelConfig();
const project = configureZitadel({ projectId: "p1" });

describe("the configuration the SDKs declare themselves", () => {
  it("accepts everything the API package accepts, and the API package accepts everything it does", () => {
    expectTypeOf<ApiConfig>().toExtend<ZitadelConfig>();
    expectTypeOf<ZitadelConfig>().toExtend<ApiConfig>();
  });

  it("is the same handle as the API package's, field for field", () => {
    expectTypeOf<ApiProject>().toExtend<ZitadelProject>();
    expectTypeOf<ZitadelProject>().toExtend<ApiProject>();
  });
});

describe("configureZitadel", () => {
  it("returns a frozen handle that carries the project and the default proxy path", () => {
    expect(project).toMatchObject({ projectId: "p1", proxyPath: "/__nextgen" });
    expect(Object.isFrozen(project)).toBe(true);
  });

  it("returns the original handle when it is called again with the same values", () => {
    expect(configureZitadel({ projectId: "p1" })).toBe(project);
  });

  it("keeps the original handle and warns when it is called again with other values", () => {
    const warnings: unknown[][] = [];
    const warn = console.warn;
    console.warn = (...args: unknown[]) => {
      warnings.push(args);
    };
    try {
      expect(configureZitadel({ projectId: "p2" })).toBe(project);
    } finally {
      console.warn = warn;
    }

    expect(warnings).toHaveLength(1);
  });
});

describe("getZitadelConfig", () => {
  it("is null before the project is configured", () => {
    expect(before).toBeNull();
  });

  it("returns the handle that configureZitadel registered", () => {
    expect(getZitadelConfig()).toBe(project);
  });
});

describe("getApi", () => {
  it("returns the same client for the same handle", () => {
    expect(getApi(project)).toBe(getApi(project));
  });
});

describe("proxyPathAttr()", () => {
  it.each([
    ["an empty path as the root", "", "/"],
    ["a path as it is", "/px", "/px"],
    ["an unset path as unset", undefined, undefined],
  ])("keeps %s", (_name, path, expected) => {
    expect(proxyPathAttr(path)).toBe(expected);
  });
});

describe("flagAttr()", () => {
  it.each([
    ["true as an empty attribute", true, ""],
    ["false as no attribute", false, undefined],
    ["an unset flag as no attribute", undefined, undefined],
  ])("maps %s", (_name, value, expected) => {
    expect(flagAttr(value)).toBe(expected);
  });
});
