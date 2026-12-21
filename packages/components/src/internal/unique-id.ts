/**
 * Monotonic counter for DOM IDs that need to be unique within a document but
 * stable across renders. Used by atoms that wire `<label for>` ↔ `<input id>`
 * inside their Shadow DOM.
 *
 * A counter beats `Math.random()` and `crypto.randomUUID()` here:
 *
 * - Tests get deterministic IDs.
 * - There's zero collision risk within a page.
 * - It's an order of magnitude faster on each component instantiation.
 */
let counter = 0;

/**
 * Makes an ID that no earlier call in the page has made.
 *
 * @param prefix - The text the ID starts with.
 * @returns The ID, which is the prefix followed by a counter.
 */
export function nextUid(prefix: string): string {
  counter += 1;
  return `${prefix}-${counter}`;
}
