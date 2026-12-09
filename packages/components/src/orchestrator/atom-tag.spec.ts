import { ATOM_TAG } from "@zitadel/config/template-tags";
import { Liquid } from "liquidjs";
import { describe, expect, it } from "vitest";

import { manifestRegistry } from "../manifests.js";
import { registerZitadelAtomTag } from "./atom-tag.js";
import { en } from "./locales/en.js";

function engineWithAtomTag(): Liquid {
  const engine = new Liquid();
  registerZitadelAtomTag(engine, en);
  return engine;
}

describe("registerZitadelAtomTag", () => {
  it("registers the tag under the atom name from the template tags", async () => {
    expect(ATOM_TAG).toBe("atom");

    const html = await engineWithAtomTag().parseAndRender('{% atom tag: "zl-alert" %}');

    expect(html.startsWith("<zl-alert")).toBe(true);
  });

  it.each(manifestRegistry.map((manifest) => manifest.tag))("draws the %s element", async (tag) => {
    const html = await engineWithAtomTag().parseAndRender(`{% atom tag: "${tag}" %}`);

    expect(html.startsWith(`<${tag}`)).toBe(true);
    expect(html.endsWith(`</${tag}>`)).toBe(true);
  });

  it("writes nothing for an atom it does not know", async () => {
    const html = await engineWithAtomTag().parseAndRender('{% atom tag: "zl-nope" %}');

    expect(html).toBe("");
  });

  it("warns with the unknown atom's name", async () => {
    const warnings: unknown[] = [];
    const warn = console.warn;
    console.warn = (message: unknown) => {
      warnings.push(message);
    };
    try {
      await engineWithAtomTag().parseAndRender('{% atom tag: "zl-nope" %}');
    } finally {
      console.warn = warn;
    }

    expect(warnings).toEqual(['[zitadel-login] {% atom %} does not know the atom "zl-nope"']);
  });
});
