import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

// Each library compares its own code with its own section of parity.json. This
// test compares the sections with each other: every type that one library has,
// every other library has too, or `differences` says why not.
const parity = JSON.parse(readFileSync(new URL("parity.json", import.meta.url), "utf8"));
const languages = ["go", "rust", "php", "node"].filter((name) => parity[name]);

// A type name starts with Zitadel. The letter case of an initialism differs
// between the languages.
const types = (section) =>
  new Set(
    Object.values(section)
      .flat()
      .filter((name) => /^Zitadel[A-Z]/.test(name))
      .map((name) => name.replace(/(Interface|Exception)$/, "").toLowerCase()),
  );

test("every library has the same types", {
  skip: languages.length < 2 && "only one library has a section",
}, () => {
  const reasons = new Set(Object.keys(parity.differences).map((name) => name.toLowerCase()));
  const found = Object.fromEntries(languages.map((name) => [name, types(parity[name])]));
  const all = new Set(languages.flatMap((name) => [...found[name]]));
  const missing = [...all]
    .filter((type) => !reasons.has(type))
    .flatMap((type) =>
      languages.filter((name) => !found[name].has(type)).map((name) => `${name}: ${type}`),
    );
  assert.deepEqual(missing, []);
});

test("every difference has a written reason", () => {
  for (const [name, reason] of Object.entries(parity.differences)) {
    assert.ok(typeof reason === "string" && reason.length > 0, name);
  }
});
