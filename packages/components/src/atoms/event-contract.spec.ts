import { describe, expect, it } from "vitest";

import { ATOMS } from "@zitadel/config/atoms";

/**
 * The atom event contract is fixed by
 * `docs/design/flowengine/flow-engine-guide.md`. The orchestrator (and any
 * Liquid template) listens for these names; renaming them is a breaking
 * change. This spec keeps the generated atom data honest.
 */
describe("atom event contract", () => {
  const expectations: Record<string, readonly string[]> = {
    "zl-account": ["zl-submit"],
    "zl-alert": ["zl-dismiss"],
    "zl-avatar": [],
    "zl-button": ["zl-submit"],
    "zl-card": [],
    "zl-checkbox": ["zl-change"],
    "zl-consent": ["zl-change"],
    "zl-field": ["zl-input", "zl-submit"],
    "zl-icon": [],
    "zl-page-shell": [],
    "zl-passkey": ["zl-passkey-result", "zl-passkey-error", "zl-passkey-started"],
    "zl-pill": [],
    "zl-select": ["zl-change"],
    "zl-sso-providers": ["zl-sso-select"],
  };

  for (const [tag, atom] of Object.entries(ATOMS)) {
    it(`${tag} emits the documented events`, () => {
      const expected = expectations[tag];
      expect(expected, `missing expectation for ${tag}`).toBeDefined();
      expect([...atom.events].sort()).toEqual([...(expected ?? [])].sort());
    });
  }

  it("uses zl-* event names exclusively", () => {
    for (const atom of Object.values(ATOMS)) {
      for (const event of atom.events) {
        expect(event.startsWith("zl-")).toBe(true);
      }
    }
  });
});
