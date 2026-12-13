import type { Liquid } from "liquidjs";

import { COMMON_ATTRS } from "@zitadel/config/template-attributes";
import { ATOMS } from "@zitadel/config/atoms";
import { ATOM_TAG } from "@zitadel/config/template-tags";

import { registerAtomTag, type AtomDefinition } from "../lib/liquid/tags/atom/index.js";

/**
 * Registers the generic `{% atom %}` tag for the Zitadel login: every atom in the generated atom data.
 * Each atom draws the keys of its `from:` value, which `prepareContext` fills with the attributes the
 * atom takes.
 */
export function registerZitadelAtomTag(engine: Liquid): void {
  const atoms: AtomDefinition[] = [];
  for (const [tag, atom] of Object.entries(ATOMS)) {
    atoms.push({
      tag,
      attrs: atom.attributes,
    });
  }

  registerAtomTag(engine, {
    name: ATOM_TAG,
    atoms,
    /** What the sanitiser keeps on a hand-written atom. */
    allowAttribute: (name) =>
      COMMON_ATTRS.includes(name) || name.startsWith("data-") || name.startsWith("aria-"),
    onDroppedAttribute: (tag, name) => {
      console.warn(`[zitadel-login] {% atom %} "${tag}" does not take "${name}"`);
    },
    onUnknownAtom: (tag) => {
      console.warn(`[zitadel-login] {% atom %} does not know the atom "${tag}"`);
    },
  });
}
