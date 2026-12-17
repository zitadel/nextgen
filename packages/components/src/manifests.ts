/**
 * Aggregate registry of every shipped `<zl-*>` atom's manifest.
 *
 * The sanitiser allows only the tags and attributes registered here, and the
 * orchestrator derives its `exportparts` forwarding from the same registry. Adding a new atom = exporting it from `./atoms/` and
 * adding its manifest to {@link manifestRegistry}.
 */
import {
  zlAccountManifest,
  zlAlertManifest,
  zlAvatarManifest,
  zlButtonManifest,
  zlCardManifest,
  zlCheckboxManifest,
  zlConsentManifest,
  zlFieldManifest,
  zlIconManifest,
  zlPageShellManifest,
  zlPasskeyManifest,
  zlPillManifest,
  zlSelectManifest,
  zlSsoProvidersManifest,
} from "./atoms/index.js";
import type { AtomManifest } from "./manifest.js";

/**
 * The manifest of every atom, in the order the registry lists them.
 */
export const manifestRegistry: readonly AtomManifest[] = [
  zlAccountManifest,
  zlAlertManifest,
  zlAvatarManifest,
  zlButtonManifest,
  zlCardManifest,
  zlCheckboxManifest,
  zlConsentManifest,
  zlFieldManifest,
  zlIconManifest,
  zlPageShellManifest,
  zlPasskeyManifest,
  zlPillManifest,
  zlSelectManifest,
  zlSsoProvidersManifest,
] as const;

/**
 * Finds the manifest of an atom by its tag.
 *
 * @param tag - The tag of the atom, such as `zl-button`.
 * @returns The manifest, or `undefined` when no atom has the tag.
 */
export function findManifest(tag: string): AtomManifest | undefined {
  return manifestRegistry.find((manifest) => manifest.tag === tag);
}

/**
 * Lists the tags of every atom the registry knows.
 *
 * @returns The tags, in registry order.
 */
export function listKnownTags(): readonly string[] {
  return manifestRegistry.map((manifest) => manifest.tag);
}

export type { AtomManifest } from "./manifest.js";
