import { LitElement } from "lit";
import { describe, expect, it as baseIt } from "vitest";

import { LocaleController } from "./locale-controller.js";

class LocaleHost extends LitElement {
  static override properties = { lang: { type: String } };

  declare lang: string;

  readonly locale = new LocaleController(this, () => {
    return { lang: this.lang, locales: undefined };
  });
}

customElements.define("test-locale-host", LocaleHost);

const it = baseIt.extend<{ host: LocaleHost }>({
  host: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest reads a fixture's dependencies from this.
    async ({}, use) => {
      const host = document.createElement("test-locale-host") as LocaleHost;
      document.body.appendChild(host);
      await use(host);
      host.remove();
    },
    { auto: true },
  ],
});

describe("LocaleController", () => {
  it("answers the language the host is given", ({ host }) => {
    host.lang = "de";

    expect(host.locale.language).toBe("de");
  });

  it("answers the English text of a key before the dictionary loads", ({ host }) => {
    host.lang = "en";

    expect(host.locale.text("action.show_password")).toBe("Show password");
  });

  it("answers the text of the host's language once the dictionary loads", async ({ host }) => {
    host.lang = "de";
    await host.updateComplete;

    await expect.poll(() => host.locale.text("action.show_password")).toBe("Passwort anzeigen");
  });

  it("fills the placeholders of a text with the values it is given", ({ host }) => {
    host.lang = "en";

    expect(host.locale.text("account.row_action", { action: "Remove", item: "Work laptop" })).toBe(
      "Remove: Work laptop",
    );
  });

  it("keeps a placeholder it has no value for", ({ host }) => {
    host.lang = "en";

    expect(host.locale.text("account.row_action", { action: "Remove" })).toBe("Remove: {item}");
  });

  it("answers the key itself for a key with no text", ({ host }) => {
    host.lang = "en";

    expect(host.locale.text("no.such.key")).toBe("no.such.key");
  });
});
