/**
 * `.zitadel/state.json` as read, before any of its sections is checked.
 *
 * @remarks
 * Nothing writes the file any more. Older projects hold a `resources` section,
 * which `publishedIds` in `state.ts` still reads; each reader narrows the
 * section it needs.
 */
export type StoredState = { readonly [section: string]: unknown };
