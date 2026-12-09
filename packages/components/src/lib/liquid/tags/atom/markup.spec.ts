import { describe, expect, it } from "vitest";

import {
  escapeAttribute,
  escapeText,
  forward,
  literal,
  nonBlank,
  text,
  writeAttribute,
} from "./markup.js";

describe("text", () => {
  it("returns a string as it is", () => {
    expect(text("Hi")).toBe("Hi");
  });

  it("writes a number out", () => {
    expect(text(42)).toBe("42");
  });

  it("writes a boolean out", () => {
    expect(text(false)).toBe("false");
  });

  it("returns empty for a value that is neither a string, number nor boolean", () => {
    expect(text({ a: 1 })).toBe("");
  });

  it("returns empty for undefined", () => {
    expect(text(undefined)).toBe("");
  });

  it("returns empty for null", () => {
    expect(text(null)).toBe("");
  });
});

describe("nonBlank", () => {
  it("returns undefined for undefined", () => {
    expect(nonBlank(undefined)).toBeUndefined();
  });

  it("returns undefined for an empty string", () => {
    expect(nonBlank("")).toBeUndefined();
  });

  it("returns undefined for white space only", () => {
    expect(nonBlank(" \t\n ")).toBeUndefined();
  });

  it("returns a value with text as it is, white space included", () => {
    expect(nonBlank("  Hi ")).toBe("  Hi ");
  });
});

describe("escapeAttribute", () => {
  it("escapes an ampersand", () => {
    expect(escapeAttribute("a & b")).toBe("a &amp; b");
  });

  it("escapes a double quote", () => {
    expect(escapeAttribute('say "hi"')).toBe("say &quot;hi&quot;");
  });

  it("escapes a less-than sign", () => {
    expect(escapeAttribute("<b>")).toBe("&lt;b&gt;");
  });

  it("escapes a greater-than sign", () => {
    expect(escapeAttribute("a > b")).toBe("a &gt; b");
  });

  it("leaves a single quote as it is", () => {
    expect(escapeAttribute("it's")).toBe("it's");
  });
});

describe("escapeText", () => {
  it("escapes an ampersand", () => {
    expect(escapeText("a & b")).toBe("a &amp; b");
  });

  it("escapes a less-than sign", () => {
    expect(escapeText("<i>")).toBe("&lt;i&gt;");
  });

  it("escapes a greater-than sign", () => {
    expect(escapeText("a > b")).toBe("a &gt; b");
  });

  it("leaves a double quote as it is", () => {
    expect(escapeText('say "hi"')).toBe('say "hi"');
  });
});

describe("literal", () => {
  it("keeps null as it is", () => {
    expect(literal(null)).toBeNull();
  });

  it("returns empty for undefined", () => {
    expect(literal(undefined)).toBe("");
  });

  it("keeps a string as it is", () => {
    expect(literal("Hi")).toBe("Hi");
  });

  it("keeps an empty string as it is", () => {
    expect(literal("")).toBe("");
  });

  it("keeps a boolean as it is", () => {
    expect(literal(true)).toBe(true);
  });

  it("unwraps a boxed string through its valueOf", () => {
    expect(literal(new String("Hi"))).toBe("Hi");
  });

  it("unwraps a boxed boolean through its valueOf", () => {
    expect(literal(new Boolean(false))).toBe(false);
  });

  it("writes a boxed number out through its valueOf", () => {
    expect(literal(new Number(7))).toBe("7");
  });

  it("writes a number out", () => {
    expect(literal(3)).toBe("3");
  });

  it("returns empty for a value whose valueOf is not a primitive", () => {
    expect(literal([])).toBe("");
  });
});

describe("writeAttribute", () => {
  it("writes nothing for undefined", () => {
    expect(writeAttribute("heading", undefined)).toBe("");
  });

  it("writes nothing for null", () => {
    expect(writeAttribute("heading", null)).toBe("");
  });

  it("writes nothing for false", () => {
    expect(writeAttribute("required", false)).toBe("");
  });

  it("writes a bare attribute for true", () => {
    expect(writeAttribute("required", true)).toBe("required");
  });

  it("writes the name and the value for a string", () => {
    expect(writeAttribute("heading", "Hi")).toBe('heading="Hi"');
  });

  it("writes an empty value for an empty string", () => {
    expect(writeAttribute("heading", "")).toBe('heading=""');
  });

  it("escapes the value", () => {
    expect(writeAttribute("heading", 'a"b')).toBe('heading="a&quot;b"');
  });
});

describe("forward", () => {
  const accepted = new Set(["heading", "footer-text", "count", "required", "data-id"]);

  it("reads a snake_case key as a kebab-case attribute", () => {
    expect(forward({ footer_text: "F" }, accepted)).toEqual({ "footer-text": "F" });
  });

  it("reads a key that is already kebab-case", () => {
    expect(forward({ "footer-text": "F" }, accepted)).toEqual({ "footer-text": "F" });
  });

  it("drops a key the element does not accept", () => {
    expect(forward({ secret: "x" }, accepted)).toEqual({});
  });

  it("drops a value that is an object", () => {
    expect(forward({ heading: { nested: true } }, accepted)).toEqual({});
  });

  it("drops a value that is null", () => {
    expect(forward({ heading: null }, accepted)).toEqual({});
  });

  it("drops a value that is undefined", () => {
    expect(forward({ heading: undefined }, accepted)).toEqual({});
  });

  it("writes a number as its text", () => {
    expect(forward({ count: 3 }, accepted)).toEqual({ count: "3" });
  });

  it("keeps a boolean as it is", () => {
    expect(forward({ required: true }, accepted)).toEqual({ required: true });
  });

  it("keeps a false boolean, so the attribute stays off when written", () => {
    expect(forward({ required: false }, accepted)).toEqual({ required: false });
  });

  it("keeps a string as it is", () => {
    expect(forward({ heading: "Hi" }, accepted)).toEqual({ heading: "Hi" });
  });

  it("reads a data attribute by its kebab-case name", () => {
    expect(forward({ data_id: "1" }, accepted)).toEqual({ "data-id": "1" });
  });

  it("reads nothing from undefined", () => {
    expect(forward(undefined, accepted)).toEqual({});
  });

  it("reads nothing from null", () => {
    expect(forward(null, accepted)).toEqual({});
  });

  it("reads nothing from a string", () => {
    expect(forward("heading", accepted)).toEqual({});
  });

  it("reads nothing from a number", () => {
    expect(forward(7, accepted)).toEqual({});
  });
});
