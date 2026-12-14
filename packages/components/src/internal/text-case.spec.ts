import { describe, expect, it } from "vitest";

import { firstCharacter, initialOf, upperFirst, usableLanguage } from "./text-case.js";

describe("usableLanguage", () => {
  it("keeps a well-formed BCP 47 tag", () => {
    expect(usableLanguage("de-CH")).toBe("de-CH");
  });

  it("drops a malformed tag so Intl does not throw", () => {
    expect(usableLanguage("en_US")).toBeUndefined();
  });

  it("drops an empty or missing tag", () => {
    expect(usableLanguage("")).toBeUndefined();
    expect(usableLanguage(undefined)).toBeUndefined();
  });
});

describe("firstCharacter", () => {
  it("keeps an emoji sequence whole", () => {
    expect(firstCharacter("👩🏽‍💻 Ada")).toBe("👩🏽‍💻");
  });

  it("keeps a character outside the Basic Multilingual Plane whole", () => {
    expect(firstCharacter("𝔘nicode")).toBe("𝔘");
  });

  it("returns an empty string for empty text", () => {
    expect(firstCharacter("")).toBe("");
  });
});

describe("upperFirst", () => {
  it("upper-cases in the language's rules", () => {
    expect(upperFirst("istanbul", "tr")).toBe("İstanbul");
  });

  it("upper-cases with the host's rules when no language is given", () => {
    expect(upperFirst("istanbul")).toBe("Istanbul");
  });

  it("leaves the rest of the text as it is", () => {
    expect(upperFirst("given name", "en")).toBe("Given name");
  });
});

describe("initialOf", () => {
  it("shows an emoji initial whole", () => {
    expect(initialOf("🦊 Fox")).toBe("🦊");
  });

  it("upper-cases the initial in the language's rules", () => {
    expect(initialOf("istanbul", "tr")).toBe("İ");
  });
});
