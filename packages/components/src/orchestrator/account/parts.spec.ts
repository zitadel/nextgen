import { readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

import { SECTION_PARTS, TAB_EXPORTPARTS } from "./parts.js";

const directory = dirname(fileURLToPath(import.meta.url));

const sources = readdirSync(directory)
  .filter((file) => {
    return (
      file.endsWith(".ts") &&
      !file.endsWith(".spec.ts") &&
      file !== "parts.ts" &&
      file !== "registry.ts"
    );
  })
  .map((file) => {
    return readFileSync(join(directory, file), "utf8");
  });

describe("the parts of the account sections", () => {
  it("lists every part a section stamps, so the page re-exports it", () => {
    const stamped = sources.flatMap((source) => {
      return [...source.matchAll(/\bpart="([a-z][a-z -]*)"/g)].flatMap((match) => {
        return (match[1] ?? "").split(" ");
      });
    });

    expect(stamped.filter((name) => !SECTION_PARTS.includes(name) && name !== "heading")).toEqual(
      [],
    );
  });

  it("re-exports the parts of the atoms under their forwarded names", () => {
    expect(TAB_EXPORTPARTS.split(", ")).toEqual(
      expect.arrayContaining(["item", "button-root", "field-input"]),
    );
  });
});
