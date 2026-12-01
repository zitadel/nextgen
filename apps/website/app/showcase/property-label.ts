/**
 * A property's name made readable, as the login labels a field that has no
 * label of its own: `familyName` → "Family name" (the docs' Collect a new
 * field at sign-up).
 */
export function labelOf(property: string): string {
  const words = property
    .replace(/([A-Z])/g, " $1")
    .toLowerCase()
    .trim();
  return words.charAt(0).toUpperCase() + words.slice(1);
}
