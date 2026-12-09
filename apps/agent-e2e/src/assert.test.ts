import { describe, expect, it } from "vitest";

import { evalAssertion, resolveAll, substitute } from "./assert.ts";

const config = {
  apps: [
    { definition: { apis: [{ kind: "mcp", scopes: [{ name: "a" }, { name: "b" }] }] } },
    { definition: { apis: [] } },
  ],
};

describe("resolveAll", () => {
  it("maps * over arrays", () => {
    expect(resolveAll(config, "apps.*.definition.apis.*.kind")).toEqual(["mcp"]);
    expect(resolveAll(config, "apps.*.definition.apis.*.scopes.*.name")).toEqual(["a", "b"]);
  });

  it("reaches nothing for a path that is not there", () => {
    expect(resolveAll(config, "apps.*.nope")).toEqual([]);
  });
});

describe("evalAssertion", () => {
  const check = (op: string, path: string | string[], value?: unknown) =>
    evalAssertion(config, { name: "x", op: op as never, path, value }).passed;

  it.each([
    ["includes", "apps.*.definition.apis.*.kind", "mcp", true],
    ["includes", "apps.*.definition.apis.*.kind", "http", false],
    ["count-gte", "apps.*.definition.apis.*.scopes.*.name", 2, true],
    ["count-gte", "apps.*.definition.apis.*.scopes.*.name", 3, false],
    ["count-eq", "apps", 2, true],
    ["exists", "apps.*.definition", undefined, true],
    ["absent", "apps.*.nope", undefined, true],
    ["matches", "apps.*.definition.apis.*.kind", "^m", true],
  ])("%s %s %j → %s", (op, path, value, expected) => {
    expect(check(op, path, value)).toBe(expected);
  });

  it("eq needs a value to be there", () => {
    expect(check("eq", "apps.*.nope", undefined)).toBe(false);
  });

  it("takes the first of several paths that resolves", () => {
    expect(check("count-eq", ["items", "apps"], 2)).toBe(true);
  });
});

describe("substitute", () => {
  it("keeps a whole reference's type and fills references inside text", () => {
    const vars = { id: "dlg_1", n: 3 };
    expect(substitute({ a: "${id}", b: "x ${id} y", c: ["${n}"], d: "${missing}" }, vars)).toEqual({
      a: "dlg_1",
      b: "x dlg_1 y",
      c: [3],
      d: "${missing}",
    });
  });
});
