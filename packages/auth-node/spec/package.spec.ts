import { readdirSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";

const dist = fileURLToPath(new URL("../dist", import.meta.url));

describe("the built package", () => {
  it("loads through require()", () => {
    const require = createRequire(import.meta.url);
    expect(require(`${dist}/index.mjs`)).toHaveProperty("ZitadelAuth");
  });

  it("needs no helper of a bundler", () => {
    const code = (readdirSync(dist, { recursive: true }) as string[])
      .filter((name) => name.endsWith(".mjs"))
      .map((name) => readFileSync(`${dist}/${name}`, "utf8"))
      .join("");
    expect(code).not.toMatch(/["']tslib["']|_usingCtx|__privateAdd/);
  });
});
