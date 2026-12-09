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
    expect(
      text({
        a: 1,
      }),
    ).toBe("");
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

  it("keeps undefined, so the attribute is left off", () => {
    expect(literal(undefined)).toBeUndefined();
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
  it.each(["data-x onclick", 'a"b', "a=b", "a>b", "", "1a"])(
    "writes nothing for the name %j",
    (name) => {
      expect(writeAttribute(name, "x")).toBe("");
      expect(writeAttribute(name, true)).toBe("");
    },
  );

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
  const allowed = (name: string): boolean => accepted.has(name);

  it("reads a snake_case key as a kebab-case attribute", () => {
    expect(
      forward(
        {
          footer_text: "F",
        },
        allowed,
      ),
    ).toEqual({
      attributes: {
        "footer-text": "F",
      },
      children: "",
    });
  });

  it("reads a key that is already kebab-case", () => {
    expect(
      forward(
        {
          "footer-text": "F",
        },
        allowed,
      ),
    ).toEqual({
      attributes: {
        "footer-text": "F",
      },
      children: "",
    });
  });

  it("drops a key the allowed check refuses", () => {
    expect(
      forward(
        {
          heading: "Hi",
        },
        () => false,
      ),
    ).toEqual({
      attributes: {},
      children: "",
    });
  });

  it("drops a key the element does not accept", () => {
    expect(
      forward(
        {
          secret: "x",
        },
        allowed,
      ),
    ).toEqual({
      attributes: {},
      children: "",
    });
  });

  it("copies a key the allowed check accepts although the element does not list it", () => {
    expect(
      forward(
        {
          data_testid: "t",
        },
        (name) => name.startsWith("data-"),
      ),
    ).toEqual({
      attributes: {
        "data-testid": "t",
      },
      children: "",
    });
  });

  it("drops a value that is an object", () => {
    expect(
      forward(
        {
          heading: {
            nested: true,
          },
        },
        allowed,
      ),
    ).toEqual({
      attributes: {},
      children: "",
    });
  });

  it("drops a value that is null", () => {
    expect(
      forward(
        {
          heading: null,
        },
        allowed,
      ),
    ).toEqual({
      attributes: {},
      children: "",
    });
  });

  it("drops a value that is undefined", () => {
    expect(
      forward(
        {
          heading: undefined,
        },
        allowed,
      ),
    ).toEqual({
      attributes: {},
      children: "",
    });
  });

  it("writes a number as its text", () => {
    expect(
      forward(
        {
          count: 3,
        },
        allowed,
      ),
    ).toEqual({
      attributes: {
        count: "3",
      },
      children: "",
    });
  });

  it("keeps a boolean as it is", () => {
    expect(
      forward(
        {
          required: true,
        },
        allowed,
      ),
    ).toEqual({
      attributes: {
        required: true,
      },
      children: "",
    });
  });

  it("keeps a false boolean, so the attribute stays off when written", () => {
    expect(
      forward(
        {
          required: false,
        },
        allowed,
      ),
    ).toEqual({
      attributes: {
        required: false,
      },
      children: "",
    });
  });

  it("keeps a string as it is", () => {
    expect(
      forward(
        {
          heading: "Hi",
        },
        allowed,
      ),
    ).toEqual({
      attributes: {
        heading: "Hi",
      },
      children: "",
    });
  });

  it("reads a data attribute by its kebab-case name", () => {
    expect(
      forward(
        {
          data_id: "1",
        },
        allowed,
      ),
    ).toEqual({
      attributes: {
        "data-id": "1",
      },
      children: "",
    });
  });

  it("writes a text key as inner text, escaped", () => {
    expect(
      forward(
        {
          text: "a <b>",
        },
        allowed,
      ),
    ).toEqual({
      attributes: {},
      children: "a &lt;b&gt;",
    });
  });

  it("does not write a text key as an attribute, even when allowed", () => {
    expect(
      forward(
        {
          text: "Hi",
        },
        () => true,
      ),
    ).toEqual({
      attributes: {},
      children: "Hi",
    });
  });

  it("writes a text key that is not a string as an attribute", () => {
    expect(
      forward(
        {
          text: 5,
        },
        () => true,
      ),
    ).toEqual({
      attributes: {
        text: "5",
      },
      children: "",
    });
  });

  it("writes a slot key as a span in that slot", () => {
    expect(
      forward(
        {
          slot_help: "Need help",
        },
        allowed,
      ),
    ).toEqual({
      attributes: {},
      children: '<span slot="help">Need help</span>',
    });
  });

  it("reads underscores in a slot key as dashes in the slot name", () => {
    expect(
      forward(
        {
          slot_form_help: "F",
        },
        allowed,
      ),
    ).toEqual({
      attributes: {},
      children: '<span slot="form-help">F</span>',
    });
  });

  it("escapes the text of a slot", () => {
    expect(
      forward(
        {
          slot_help: "a & b",
        },
        allowed,
      ),
    ).toEqual({
      attributes: {},
      children: '<span slot="help">a &amp; b</span>',
    });
  });

  it("escapes the name of a slot", () => {
    expect(
      forward(
        {
          'slot_a"b': "H",
        },
        allowed,
      ),
    ).toEqual({
      attributes: {},
      children: '<span slot="a&quot;b">H</span>',
    });
  });

  it("does not write a slot key as an attribute, even when allowed", () => {
    expect(
      forward(
        {
          slot_help: "H",
        },
        () => true,
      ),
    ).toEqual({
      attributes: {},
      children: '<span slot="help">H</span>',
    });
  });

  it("skips a slot key whose value is blank", () => {
    expect(
      forward(
        {
          slot_help: "  ",
        },
        allowed,
      ),
    ).toEqual({
      attributes: {},
      children: "",
    });
  });

  it("skips a slot key whose value is not a string", () => {
    expect(
      forward(
        {
          slot_help: 3,
        },
        allowed,
      ),
    ).toEqual({
      attributes: {},
      children: "",
    });
  });

  it("writes the slots in key order", () => {
    expect(
      forward(
        {
          slot_a: "1",
          slot_b: "2",
        },
        allowed,
      ),
    ).toEqual({
      attributes: {},
      children: '<span slot="a">1</span><span slot="b">2</span>',
    });
  });

  it("writes the text before the slots, whatever the key order", () => {
    expect(
      forward(
        {
          slot_help: "H",
          text: "T",
        },
        allowed,
      ),
    ).toEqual({
      attributes: {},
      children: 'T<span slot="help">H</span>',
    });
  });

  it("reads nothing from undefined", () => {
    expect(forward(undefined, allowed)).toEqual({
      attributes: {},
      children: "",
    });
  });

  it("reads nothing from null", () => {
    expect(forward(null, allowed)).toEqual({
      attributes: {},
      children: "",
    });
  });

  it("reads nothing from a string", () => {
    expect(forward("heading", allowed)).toEqual({
      attributes: {},
      children: "",
    });
  });

  it("reads nothing from a number", () => {
    expect(forward(7, allowed)).toEqual({
      attributes: {},
      children: "",
    });
  });
});
