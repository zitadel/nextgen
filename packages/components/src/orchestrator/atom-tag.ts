// Registers the generic {% atom %} tag for the Zitadel login: every atom in
// the manifest registry, each with its binder from atom-binders.ts.
import type { Liquid } from "liquidjs";

import { ATOM_TAG } from "@zitadel/config/template-tags";

import { registerAtomTag, type AtomDefinition } from "../lib/liquid/tags/atom/index.js";
import { manifestRegistry } from "../manifests.js";
import { ZITADEL_BINDERS, type ZitadelAtomScope } from "./atom-binders.js";
import type { Locale } from "./locales/en.js";

export function registerZitadelAtomTag(engine: Liquid, locale: Locale): void {
  const atoms: AtomDefinition<ZitadelAtomScope>[] = [];
  for (const manifest of manifestRegistry) {
    atoms.push({
      tag: manifest.tag,
      attrs: manifest.attrs,
      bind: ZITADEL_BINDERS[manifest.tag],
    });
  }

  registerAtomTag<ZitadelAtomScope>(engine, {
    name: ATOM_TAG,
    atoms,
    scope: (base) => ({ ...base, locale }),
    onUnknownAtom: (tag) => {
      console.warn(`[zitadel-login] {% atom %} does not know the atom "${tag}"`);
    },
  });
}
