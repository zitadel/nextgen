/**
 * Locale-aware casing and character slicing. `toUpperCase` ignores the page's
 * language (Turkish dotted `i`), and `charAt` splits a character made of more
 * than one code unit (an emoji, a letter with a combining mark).
 */

/**
 * The language tag when the platform accepts it, else `undefined` for the
 * host's default. A malformed tag such as `en_US` makes `Intl` throw.
 *
 * @param tag - A BCP 47 language tag, or an empty or missing value.
 * @returns The tag as given, or `undefined`.
 */
export function usableLanguage(tag: string | undefined): string | undefined {
  if (tag === undefined || tag === "") return undefined;
  try {
    Intl.getCanonicalLocales(tag);
    return tag;
  } catch {
    return undefined;
  }
}

/**
 * The language of the page, read from `<html lang>`, or `undefined` when the
 * page sets none or there is no document.
 *
 * @returns The usable language tag, or `undefined`.
 */
export function pageLanguage(): string | undefined {
  return typeof document === "undefined"
    ? undefined
    : usableLanguage(document.documentElement.lang);
}

/**
 * The first user-perceived character of a text, kept whole when it spans
 * several code units.
 *
 * @param text - Any text.
 * @returns The first grapheme cluster, or an empty string for empty text.
 */
export function firstCharacter(text: string): string {
  const [first] = new Intl.Segmenter(undefined, { granularity: "grapheme" }).segment(text);
  return first?.segment ?? "";
}

/**
 * The first character upper-cased in the language's rules, the rest unchanged.
 *
 * @param text - Any text.
 * @param language - The language tag, or `undefined` for the host's default.
 * @returns The text with its first character upper-cased.
 */
export function upperFirst(text: string, language?: string): string {
  const first = firstCharacter(text);
  return first.toLocaleUpperCase(language) + text.slice(first.length);
}

/**
 * The initial an avatar shows for a label: its first character, upper-cased
 * in the language's rules.
 *
 * @param label - The label the initial comes from.
 * @param language - The language tag, or `undefined` for the host's default.
 * @returns The initial, or an empty string for an empty label.
 */
export function initialOf(label: string, language?: string): string {
  return firstCharacter(label).toLocaleUpperCase(language);
}
