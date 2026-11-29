import { describe, expect, it } from "vitest";

import { clientReferenceModule } from "./client-references.js";

/**
 * Builds the reference module the plugin should emit for the given export names.
 *
 * @param names - The exported names, in source order.
 * @returns The expected module source.
 */
function references(...names: string[]): string {
  return names
    .flatMap((name, index) => {
      return [
        `function reference${index}() { throw new Error("${name} is a client reference and cannot be called on the server"); }`,
        `export { reference${index} as "${name}" };`,
      ];
    })
    .join("\n");
}

describe("clientReferenceModule", () => {
  it("leaves a module without the directive alone", () => {
    expect(clientReferenceModule("export function a() {}")).toBeNull();
  });

  it("leaves a module that only mentions the directive in a string alone", () => {
    expect(clientReferenceModule('export const a = "use client";')).toBeNull();
  });

  it("finds the directive after a comment and another directive", () => {
    const code = '/*! banner */\n"use strict";\n"use client";\nexport function a() {}';

    expect(clientReferenceModule(code)).toBe(references("a"));
  });

  it("replaces exported functions and classes", () => {
    const code = '"use client";\nexport function a() {}\nexport class B {}';

    expect(clientReferenceModule(code)).toBe(references("a", "B"));
  });

  it("replaces exported variables, destructured ones included", () => {
    const code = '"use client";\nexport const a = 1, { b, c: [d], ...e } = {}, [f = 1, ...g] = [];';

    expect(clientReferenceModule(code)).toBe(references("a", "b", "d", "e", "f", "g"));
  });

  it("replaces export lists, renamed and string names included", () => {
    const code = '"use client";\nconst a = 1;\nexport { a, a as b, a as "c-d" };';

    expect(clientReferenceModule(code)).toBe(references("a", "b", "c-d"));
  });

  it("replaces the default export", () => {
    expect(clientReferenceModule('"use client";\nexport default function () {}')).toBe(
      references("default"),
    );
  });

  it("replaces a namespace re-export", () => {
    expect(clientReferenceModule('"use client";\nexport * as a from "./a.js";')).toBe(
      references("a"),
    );
  });

  it("refuses export * because its names are unknown", () => {
    expect(() => {
      return clientReferenceModule('"use client";\nexport * from "./a.js";');
    }).toThrow('a "use client" module cannot use `export *`: its names are unknown');
  });

  it("fails on a module that mentions the directive but does not parse", () => {
    expect(() => {
      return clientReferenceModule('"use client";\nexport const a = ;');
    }).toThrow('a module that mentions "use client" does not parse');
  });

  it("empties a client module without exports so its code never runs", () => {
    expect(clientReferenceModule('"use client";\ncustomElements.define("a-b", class {});')).toBe(
      "export {};",
    );
  });
});
