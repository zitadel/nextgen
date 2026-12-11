import { describe, expect, it } from "vitest";

import { ASKS } from "./ask-rows";
import { SESSION } from "./session";
import { KEYWORDS, keyword, SEARCHED, ZITADEL_DOES } from "./zitadel-does";

describe("KEYWORDS", () => {
  it("gives every keyword to one part only", () => {
    const names = ZITADEL_DOES.flatMap(({ parts }) =>
      parts.flatMap((part) => part.chips ?? [part.term]),
    );
    expect(names.length).toBe(KEYWORDS.size);
  });

  it("brightens only keywords some built part has", () => {
    for (const name of SEARCHED) {
      expect(keyword(name).part.planned ?? false).toBe(false);
    }
  });
});

describe("ASKS", () => {
  it("has a row for each ask of the hero's session, in its order", () => {
    expect(ASKS.map(({ ask }) => ask)).toEqual(SESSION.map(({ ask }) => ask));
  });

  it("names only keywords of parts that are built", () => {
    for (const { keywords } of ASKS) {
      for (const name of keywords) {
        expect(keyword(name).part.planned ?? false).toBe(false);
      }
    }
  });
});
