import { describe, expect, it } from "vitest";

import { registerAtomTag } from "./register.js";
import type { AtomScope, AtomTagOptions } from "./types.js";

const { Liquid } = await import("liquidjs");

type Filter = Parameters<InstanceType<typeof Liquid>["registerFilter"]>[1];

const render = async <S extends AtomScope = AtomScope>(
  template: string,
  options: AtomTagOptions<S>,
  context: Record<string, unknown> = {},
  filters: Record<string, Filter> = {},
): Promise<string> => {
  const engine = new Liquid({
    outputEscape: "escape",
    jsTruthy: true,
  });
  for (const [name, filter] of Object.entries(filters)) {
    engine.registerFilter(name, filter);
  }
  registerAtomTag(engine, options);
  return engine.parseAndRender(template, context);
};

const CARD = {
  tag: "x-card",
  attrs: ["heading", "footer-text", "count", "required", "secret"],
};

const CARD_TEMPLATE = '{% atom tag: "x-card", from: card %}';

describe("the default binding", () => {
  it("writes the source's attributes on the element", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
      },
      {
        card: {
          heading: "Hi",
        },
      },
    );
    expect(html).toBe('<x-card heading="Hi"></x-card>');
  });

  it("reads a snake_case source key as a kebab-case attribute", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
      },
      {
        card: {
          footer_text: "F",
        },
      },
    );
    expect(html).toBe('<x-card footer-text="F"></x-card>');
  });

  it("drops a source key the element does not accept", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
      },
      {
        card: {
          title: "Hi",
        },
      },
    );
    expect(html).toBe("<x-card></x-card>");
  });

  it("drops a source value that is an object", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
      },
      {
        card: {
          heading: {
            text: "Hi",
          },
        },
      },
    );
    expect(html).toBe("<x-card></x-card>");
  });

  it("writes a source number as its text", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
      },
      {
        card: {
          count: 3,
        },
      },
    );
    expect(html).toBe('<x-card count="3"></x-card>');
  });

  it("writes a source true as a bare attribute", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
      },
      {
        card: {
          required: true,
        },
      },
    );
    expect(html).toBe("<x-card required></x-card>");
  });

  it("leaves off a source false", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
      },
      {
        card: {
          required: false,
        },
      },
    );
    expect(html).toBe("<x-card></x-card>");
  });

  it("reads nothing from a source that is not an object", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
      },
      {
        card: "Hi",
      },
    );
    expect(html).toBe("<x-card></x-card>");
  });

  it("reads nothing when the template gives no source", async () => {
    const html = await render('{% atom tag: "x-card" %}', {
      atoms: [CARD],
    });
    expect(html).toBe("<x-card></x-card>");
  });

  it("escapes a source value in an attribute", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
      },
      {
        card: {
          heading: 'a"b<c>&d',
        },
      },
    );
    expect(html).toBe('<x-card heading="a&quot;b&lt;c&gt;&amp;d"></x-card>');
  });

  it("copies a data key by its kebab-case name, although the element does not list it", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
      },
      {
        card: {
          data_testid: "t",
        },
      },
    );
    expect(html).toBe('<x-card data-testid="t"></x-card>');
  });

  it("copies an aria key by its kebab-case name, although the element does not list it", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
      },
      {
        card: {
          aria_label: "Close",
        },
      },
    );
    expect(html).toBe('<x-card aria-label="Close"></x-card>');
  });

  it("drops a data key when a custom allowAttribute replaces the default", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
        allowAttribute: (name) => name.startsWith("x-"),
      },
      {
        card: {
          data_testid: "t",
        },
      },
    );
    expect(html).toBe("<x-card></x-card>");
  });

  it("writes a text key as the inner text, escaped", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
      },
      {
        card: {
          text: "Hi <b>",
        },
      },
    );
    expect(html).toBe("<x-card>Hi &lt;b&gt;</x-card>");
  });

  it("writes a slot key as a span in that slot", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
      },
      {
        card: {
          slot_help: "Need help",
        },
      },
    );
    expect(html).toBe('<x-card><span slot="help">Need help</span></x-card>');
  });

  it("writes the text key before the slot spans", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
      },
      {
        card: {
          slot_help: "Need help",
          text: "Hi",
        },
      },
    );
    expect(html).toBe('<x-card>Hi<span slot="help">Need help</span></x-card>');
  });

  it("skips a slot key whose value is blank", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
      },
      {
        card: {
          slot_help: " ",
        },
      },
    );
    expect(html).toBe("<x-card></x-card>");
  });
});

describe("literals written in the template", () => {
  it("removes a binder attribute when the literal is nil", async () => {
    const html = await render(
      '{% atom tag: "x-card", from: card, heading: nil %}',
      {
        atoms: [CARD],
      },
      {
        card: {
          heading: "Hi",
        },
      },
    );
    expect(html).toBe("<x-card></x-card>");
  });

  it("writes an empty attribute when the literal is an empty string", async () => {
    const html = await render(
      '{% atom tag: "x-card", from: card, heading: "" %}',
      {
        atoms: [CARD],
      },
      {
        card: {
          heading: "Hi",
        },
      },
    );
    expect(html).toBe('<x-card heading=""></x-card>');
  });

  it("writes an empty attribute when the literal is blank", async () => {
    const html = await render(
      '{% atom tag: "x-card", from: card, heading: blank %}',
      {
        atoms: [CARD],
      },
      {
        card: {
          heading: "Hi",
        },
      },
    );
    expect(html).toBe('<x-card heading=""></x-card>');
  });

  it("writes an empty attribute when the literal is empty", async () => {
    const html = await render(
      '{% atom tag: "x-card", from: card, heading: empty %}',
      {
        atoms: [CARD],
      },
      {
        card: {
          heading: "Hi",
        },
      },
    );
    expect(html).toBe('<x-card heading=""></x-card>');
  });

  it("writes a bare attribute when the literal is true", async () => {
    const html = await render(
      '{% atom tag: "x-card", from: card, required: true %}',
      {
        atoms: [CARD],
      },
      {
        card: {},
      },
    );
    expect(html).toBe("<x-card required></x-card>");
  });

  it("drops a binder attribute when the literal is false", async () => {
    const html = await render(
      '{% atom tag: "x-card", from: card, required: false %}',
      {
        atoms: [CARD],
      },
      {
        card: {
          required: true,
        },
      },
    );
    expect(html).toBe("<x-card></x-card>");
  });

  it("writes a number literal as its text", async () => {
    const html = await render('{% atom tag: "x-card", count: 5 %}', {
      atoms: [CARD],
    });
    expect(html).toBe('<x-card count="5"></x-card>');
  });

  it("overrides a binder attribute with the literal", async () => {
    const html = await render(
      '{% atom tag: "x-card", from: card, heading: "Yo" %}',
      {
        atoms: [CARD],
      },
      {
        card: {
          heading: "Hi",
        },
      },
    );
    expect(html).toBe('<x-card heading="Yo"></x-card>');
  });

  it("escapes a string literal in an attribute", async () => {
    const html = await render('{% atom tag: "x-card", heading: "a & b" %}', {
      atoms: [CARD],
    });
    expect(html).toBe('<x-card heading="a &amp; b"></x-card>');
  });
});

describe("reserved keys", () => {
  it("never writes the tag key, even when the element lists it", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [
          {
            tag: "x-card",
            attrs: ["tag"],
          },
        ],
      },
      {
        card: {},
      },
    );
    expect(html).toBe("<x-card></x-card>");
  });

  it("never writes the from key, even when the element lists it", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [
          {
            tag: "x-card",
            attrs: ["from"],
          },
        ],
      },
      {
        card: {},
      },
    );
    expect(html).toBe("<x-card></x-card>");
  });

  it("never writes the tag key, even when allowAttribute accepts every name", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
        allowAttribute: () => true,
      },
      {
        card: {},
      },
    );
    expect(html).toBe("<x-card></x-card>");
  });
});

describe("attributes outside the definition", () => {
  it("drops a template attribute the element does not list", async () => {
    const html = await render('{% atom tag: "x-card", title: "Hi" %}', {
      atoms: [CARD],
    });
    expect(html).toBe("<x-card></x-card>");
  });

  it.each([
    ["data-id", "1"],
    ["aria-label", "Close"],
    ["class", "wide"],
    ["slot", "footer"],
  ])("writes %s by default", async (name, value) => {
    const html = await render(`{% atom tag: "x-card", ${name}: "${value}" %}`, {
      atoms: [CARD],
    });
    expect(html).toBe(`<x-card ${name}="${value}"></x-card>`);
  });

  it.each(["dataset", "data", "onclick", "aria"])("drops %s by default", async (name) => {
    const html = await render(`{% atom tag: "x-card", ${name}: "1" %}`, {
      atoms: [CARD],
    });
    expect(html).toBe("<x-card></x-card>");
  });

  it("writes a name the custom allowAttribute accepts", async () => {
    const html = await render('{% atom tag: "x-card", x-state: "on" %}', {
      atoms: [CARD],
      allowAttribute: (name) => name.startsWith("x-"),
    });
    expect(html).toBe('<x-card x-state="on"></x-card>');
  });

  it("drops a data attribute when a custom allowAttribute replaces the default", async () => {
    const html = await render('{% atom tag: "x-card", data-id: "1" %}', {
      atoms: [CARD],
      allowAttribute: (name) => name.startsWith("x-"),
    });
    expect(html).toBe("<x-card></x-card>");
  });

  it("writes an element-listed attribute that allowAttribute refuses", async () => {
    const html = await render('{% atom tag: "x-card", heading: "Hi" %}', {
      atoms: [CARD],
      allowAttribute: () => false,
    });
    expect(html).toBe('<x-card heading="Hi"></x-card>');
  });
});

describe("tag name and definitions", () => {
  it("registers the tag under a custom name", async () => {
    const html = await render(
      '{% zl tag: "x-card", from: card %}',
      {
        atoms: [CARD],
        name: "zl",
      },
      {
        card: {
          heading: "Hi",
        },
      },
    );
    expect(html).toBe('<x-card heading="Hi"></x-card>');
  });

  it("draws the atom registered under the tag", async () => {
    const html = await render('{% atom tag: "x-other" %}', {
      atoms: [
        CARD,
        {
          tag: "x-other",
          attrs: ["heading"],
        },
      ],
    });
    expect(html).toBe("<x-other></x-other>");
  });
});

describe("binders", () => {
  it("writes the attributes the binder returns", async () => {
    const html = await render(
      '{% atom tag: "x-card", from: card %}',
      {
        atoms: [
          {
            tag: "x-card",
            attrs: ["heading"],
            bind: (source) => ({
              attributes: {
                heading: String(source),
              },
            }),
          },
        ],
      },
      {
        card: "Hi",
      },
    );
    expect(html).toBe('<x-card heading="Hi"></x-card>');
  });

  it("places the children the binder returns inside the element", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [
          {
            tag: "x-card",
            attrs: ["heading"],
            bind: () => ({
              attributes: {},
              children: "<b>Hi</b>",
            }),
          },
        ],
      },
      {
        card: {},
      },
    );
    expect(html).toBe("<x-card><b>Hi</b></x-card>");
  });

  it("places the children as the binder wrote them", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [
          {
            tag: "x-card",
            attrs: ["heading"],
            bind: () => ({
              attributes: {},
              children: "a &amp; <i>b</i>",
            }),
          },
        ],
      },
      {
        card: {},
      },
    );
    expect(html).toBe("<x-card>a &amp; <i>b</i></x-card>");
  });

  it("does not forward the source when the binder is given", async () => {
    const html = await render(
      CARD_TEMPLATE,
      {
        atoms: [
          {
            tag: "x-card",
            attrs: ["heading"],
            bind: () => ({
              attributes: {},
            }),
          },
        ],
      },
      {
        card: {
          heading: "Hi",
        },
      },
    );
    expect(html).toBe("<x-card></x-card>");
  });
});

describe("scope", () => {
  type Greeting = AtomScope & {
    readonly greeting: string;
  };

  it("gives the binder the scope the host extends", async () => {
    const html = await render<Greeting>('{% atom tag: "x-card" %}', {
      atoms: [
        {
          tag: "x-card",
          attrs: ["heading"],
          bind: (_source, scope) => ({
            attributes: {
              heading: scope.greeting,
            },
          }),
        },
      ],
      scope: (base) => ({
        ...base,
        greeting: "hello",
      }),
    });
    expect(html).toBe('<x-card heading="hello"></x-card>');
  });

  it("runs a registered filter with the arguments the binder passes", async () => {
    const html = await render(
      '{% atom tag: "x-card" %}',
      {
        atoms: [
          {
            tag: "x-card",
            attrs: ["heading"],
            bind: (_source, scope) => ({
              attributes: {
                heading: String(scope.filter("shout", "hi")),
              },
            }),
          },
        ],
      },
      {},
      {
        shout: (word: unknown) => String(word).toUpperCase(),
      },
    );
    expect(html).toBe('<x-card heading="HI"></x-card>');
  });

  it("runs a filter registered with its options object", async () => {
    const html = await render(
      '{% atom tag: "x-card" %}',
      {
        atoms: [
          {
            tag: "x-card",
            attrs: ["heading"],
            bind: (_source, scope) => ({
              attributes: {
                heading: String(scope.filter("shout", "hi")),
              },
            }),
          },
        ],
      },
      {},
      {
        shout: {
          handler: (word: unknown) => String(word).toUpperCase(),
          raw: false,
        },
      },
    );
    expect(html).toBe('<x-card heading="HI"></x-card>');
  });

  it("gives a filter the render context", async () => {
    const html = await render(
      '{% atom tag: "x-card" %}',
      {
        atoms: [
          {
            tag: "x-card",
            attrs: ["heading"],
            bind: (_source, scope) => ({
              attributes: {
                heading: String(scope.filter("name")),
              },
            }),
          },
        ],
      },
      {
        name: "Ada",
      },
      {
        name: function (this: {
          context: {
            getSync: (path: string[]) => unknown;
          };
        }) {
          return this.context.getSync(["name"]);
        },
      },
    );
    expect(html).toBe('<x-card heading="Ada"></x-card>');
  });

  it("leaves off an attribute whose override is a variable that is not set", async () => {
    const html = await render('{% atom tag: "x-card", from: card, required: missing %}', {
      atoms: [CARD],
    });
    expect(html).toBe("<x-card></x-card>");
  });

  it("returns undefined from a filter that is not registered", async () => {
    const html = await render('{% atom tag: "x-card" %}', {
      atoms: [
        {
          tag: "x-card",
          attrs: ["heading"],
          bind: (_source, scope) => ({
            attributes: {
              heading: typeof scope.filter("nope"),
            },
          }),
        },
      ],
    });
    expect(html).toBe('<x-card heading="undefined"></x-card>');
  });

  it("reads a template variable through the scope", async () => {
    const html = await render(
      '{% atom tag: "x-card" %}',
      {
        atoms: [
          {
            tag: "x-card",
            attrs: ["heading"],
            bind: (_source, scope) => ({
              attributes: {
                heading: String(scope.variable("title")),
              },
            }),
          },
        ],
      },
      {
        title: "Hi",
      },
    );
    expect(html).toBe('<x-card heading="Hi"></x-card>');
  });

  it("reads a variable set by assign through the scope", async () => {
    const html = await render('{% assign title = "Assigned" %}{% atom tag: "x-card" %}', {
      atoms: [
        {
          tag: "x-card",
          attrs: ["heading"],
          bind: (_source, scope) => ({
            attributes: {
              heading: String(scope.variable("title")),
            },
          }),
        },
      ],
    });
    expect(html).toBe('<x-card heading="Assigned"></x-card>');
  });
});

describe("unknown atoms", () => {
  it("returns empty markup for a tag that is not registered", async () => {
    const unknown: string[] = [];
    const html = await render('{% atom tag: "nope" %}', {
      atoms: [CARD],
      onUnknownAtom: (tag) => {
        unknown.push(tag);
      },
    });
    expect(html).toBe("");
  });

  it("reports the tag that is not registered", async () => {
    const unknown: string[] = [];
    await render('{% atom tag: "nope" %}', {
      atoms: [CARD],
      onUnknownAtom: (tag) => {
        unknown.push(tag);
      },
    });
    expect(unknown).toEqual(["nope"]);
  });

  it("does not report a registered tag", async () => {
    const unknown: string[] = [];
    await render(
      CARD_TEMPLATE,
      {
        atoms: [CARD],
        onUnknownAtom: (tag) => {
          unknown.push(tag);
        },
      },
      {
        card: {},
      },
    );
    expect(unknown).toEqual([]);
  });

  it("returns empty markup for an unknown atom when no callback is given", async () => {
    const html = await render('{% atom tag: "nope" %}', {
      atoms: [CARD],
    });
    expect(html).toBe("");
  });

  it("reports an empty tag name when the template gives no tag", async () => {
    const unknown: string[] = [];
    const html = await render(
      "{% atom from: card %}",
      {
        atoms: [CARD],
        onUnknownAtom: (tag) => {
          unknown.push(tag);
        },
      },
      {
        card: {
          heading: "Hi",
        },
      },
    );
    expect(html).toBe("");
    expect(unknown).toEqual([""]);
  });

  it("reports an empty tag name when the tag is not a string", async () => {
    const unknown: string[] = [];
    const html = await render("{% atom tag: 5 %}", {
      atoms: [CARD],
      onUnknownAtom: (tag) => {
        unknown.push(tag);
      },
    });
    expect(html).toBe("");
    expect(unknown).toEqual([""]);
  });
});

describe("a filter in an argument", () => {
  it("refuses a template that filters an argument", async () => {
    await expect(
      render('{% atom tag: "x-card", heading: "key" | upcase %}', {
        atoms: [CARD],
      }),
    ).rejects.toThrow('takes only "name: value" pairs');
  });

  it("accepts a pipe inside a quoted value", async () => {
    const html = await render('{% atom tag: "x-card", heading: "a | b" %}', {
      atoms: [CARD],
    });

    expect(html).toBe('<x-card heading="a | b"></x-card>');
  });
});

describe("an override", () => {
  it("keeps the source's value when its variable is not set", async () => {
    const html = await render(
      '{% atom tag: "x-card", from: card, heading: missing %}',
      {
        atoms: [CARD],
      },
      {
        card: {
          heading: "Hi",
        },
      },
    );

    expect(html).toBe('<x-card heading="Hi"></x-card>');
  });

  it("reports an attribute the element does not accept", async () => {
    const dropped: string[] = [];

    await render('{% atom tag: "x-card", lable: "Hi" %}', {
      atoms: [CARD],
      onDroppedAttribute: (tag, name) => {
        dropped.push(`${tag} ${name}`);
      },
    });

    expect(dropped).toEqual(["x-card lable"]);
  });
});

describe("malformed arguments", () => {
  it.each([
    'tag: "x-card", heading = "Hi"',
    'tag: "x-card", heading: "a" "b"',
    'tag: "x-card" ; heading: "Hi"',
    'tag: "x-card", heading: "Hi" if loading',
    'tag: "x-card", from: (card)',
  ])("refuses %s", async (args) => {
    await expect(
      render(`{% atom ${args} %}`, {
        atoms: [CARD],
      }),
    ).rejects.toThrow('takes only "name: value" pairs');
  });
});
