// Registers the generic {% atom %} tag for the Zitadel login: every atom in
// the manifest registry. Each atom draws the keys of its `from:` value, which
// prepareContext fills with the attributes the atom takes.
import type { Liquid } from "liquidjs";

import { ATOM_TAG } from "@zitadel/config/template-tags";

import { registerAtomTag, type AtomDefinition } from "../lib/liquid/tags/atom/index.js";
import { manifestRegistry } from "../manifests.js";

export function registerZitadelAtomTag(engine: Liquid): void {
  const atoms: AtomDefinition[] = [];
  for (const manifest of manifestRegistry) {
    atoms.push({
      tag: manifest.tag,
      attrs: manifest.attrs,
    });
  }

  registerAtomTag(engine, {
    name: ATOM_TAG,
    atoms,
    onUnknownAtom: (tag) => {
      console.warn(`[zitadel-login] {% atom %} does not know the atom "${tag}"`);
    },
  });
}
