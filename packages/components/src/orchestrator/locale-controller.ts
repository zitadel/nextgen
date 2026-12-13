import { Task } from "@lit/task";
import type { ReactiveControllerHost } from "lit";

import { type Locale, Translations } from "./locales/index.js";

/**
 * The language and the custom dictionaries an element reads its texts from.
 */
export interface LocaleSettings {
  /**
   * The BCP 47 tag the element is set to, or an empty string when it is not set.
   */
  readonly lang: string;
  /**
   * The custom dictionaries keyed by language code, merged over the built-in dictionaries.
   */
  readonly locales: Readonly<Record<string, Partial<Locale>>> | undefined;
}

/**
 * Loads the dictionary of the element's language with its `locales` merged over it, and answers the
 * text of a key. English is shown until the dictionary has loaded, and a key without text shows the
 * key itself. The language is `lang`, else the browser's, else the page's.
 */
export class LocaleController {
  /**
   * The dictionary of the language, reloaded whenever `lang` or `locales` changes.
   */
  private readonly dictionary: Task<readonly [string, LocaleSettings["locales"]], Translations>;

  /**
   * The settings the element reads its language and dictionaries from.
   */
  private readonly settings: () => LocaleSettings;

  /**
   * Registers the controller with its host and starts loading the dictionary.
   *
   * @param host - The element whose texts are shown.
   * @param settings - Reads the element's current `lang` and `locales`.
   */
  constructor(host: ReactiveControllerHost, settings: () => LocaleSettings) {
    this.settings = settings;
    this.dictionary = new Task(host, {
      args: () => {
        const current = settings();
        return [resolveLanguage(current.lang), current.locales] as const;
      },
      task: ([language, locales]) => Translations.load(language, locales),
    });
  }

  /**
   * The language tag the element renders in.
   *
   * @returns The BCP 47 tag, or an empty string when none is known.
   */
  get language(): string {
    return resolveLanguage(this.settings().lang);
  }

  /**
   * The text of a locale key in the language of the element.
   *
   * @param key - The key, such as `logout.profile`.
   * @param values - The values of the `{name}` placeholders of the text.
   * @returns The text, or the key itself when no dictionary has it.
   */
  text(key: string, values?: Readonly<Record<string, string>>): string {
    const texts =
      this.dictionary.value?.texts ??
      Translations.english(this.language, this.settings().locales).texts;
    const template = texts[key] ?? key;
    if (values === undefined) {
      return template;
    }
    return template.replace(/\{(\w+)\}/g, (placeholder, name: string) => {
      return values[name] ?? placeholder;
    });
  }
}

/**
 * The language tag an element renders in: `lang`, else the browser's language, else the page's.
 *
 * @param lang - The element's `lang`, empty when it is not set.
 * @returns The BCP 47 tag, or an empty string when none is known.
 */
function resolveLanguage(lang: string): string {
  return (
    lang ||
    (typeof navigator !== "undefined" ? navigator.language : "") ||
    (typeof document !== "undefined" ? document.documentElement.lang : "")
  );
}
