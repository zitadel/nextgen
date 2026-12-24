/**
 * How ids and promises name the way somebody comes in: `password`, or the
 * connection they come through. A connection goes by its slug, which its
 * author picks freely, so a slug that already means something else in an id
 * or a promise gets a prefix no slug can have.
 */
const TAKEN: ReadonlySet<string> = new Set(["password", "passkey", "new", "everyone"]);
const PREFIX = "connection:";

/** The way in through the connection `slug`. */
export const wayThrough = (slug: string): string => (TAKEN.has(slug) ? `${PREFIX}${slug}` : slug);

/** The slug of the connection a way in goes through; nothing for `password`. */
export function connectionOf(way: string): string | undefined {
  if (way.startsWith(PREFIX)) {
    return way.slice(PREFIX.length);
  }
  return TAKEN.has(way) ? undefined : way;
}

/** How someone signed up, by their way in. */
export const howOf = (way: string): string => {
  if (way === "password") {
    return "with a password";
  }
  // "with password" would read as the other one.
  return way.startsWith(PREFIX) ? `with the ${connectionOf(way)} connection` : `with ${way}`;
};
