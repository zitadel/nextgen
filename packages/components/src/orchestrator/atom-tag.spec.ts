import { ATOM_NAMES, ATOM_TAG } from "@zitadel/config/template-tags";
import { Liquid } from "liquidjs";
import { describe, expect, it } from "vitest";

import { manifestRegistry } from "../manifests.js";
import { registerZitadelAtomTag } from "./atom-tag.js";
import { en } from "./locales/en.js";
import { createLiquidEngine } from "./liquid.js";
import { prepareContext } from "./prepare-context.js";
import type { LiquidContext } from "./template-context.js";

function engineWithAtomTag(): Liquid {
  const engine = new Liquid();
  registerZitadelAtomTag(engine);
  return engine;
}

// A login step with nothing on it but what a test sets.
function contextOf(overrides: Partial<LiquidContext>): LiquidContext {
  return {
    step: {} as LiquidContext["step"],
    fields: [],
    actions: [],
    gates: {},
    sso_providers: [],
    challenge: null,
    identifier: null,
    consent: null,
    client: null,
    messages: [],
    identity: null,
    errors: [],
    branding: {},
    loading: false,
    pending_action: null,
    ...overrides,
  } as LiquidContext;
}

// The step that draws each atom, and the prepared value the template passes
// to it. An atom without one is drawn with no `from:`.
const sources: Record<
  string,
  {
    context: Partial<LiquidContext>;
    from: string;
  }
> = {
  "zl-account": {
    context: {
      identifier: {
        value: "ada@acme.com",
        autocomplete: "username",
      },
    },
    from: "identifier.props",
  },
  "zl-alert": {
    context: {
      messages: [
        {
          level: "info",
          text_key: "register.action.sign_in.lead",
        },
      ],
    },
    from: "messages[0].props",
  },
  "zl-button": {
    context: {
      actions: [
        {
          name: "submit",
          kind: "submit",
          text_key: "action.cancel",
        },
      ],
    },
    from: "actions[0].props",
  },
  "zl-checkbox": {
    context: {
      fields: [
        {
          name: "accept",
          type: "checkbox",
          text_key: "identifier.field.email",
        },
      ],
    },
    from: "fields[0].props",
  },
  "zl-consent": {
    context: {
      consent: {
        client: {
          client_id: "acme",
          name: "Acme Notes",
          redirect_host: "notes.acme.com",
        },
        resource: "https://api.acme.com",
        scopes: [],
      },
    },
    from: "consent.props",
  },
  "zl-field": {
    context: {
      fields: [
        {
          name: "email",
          type: "text",
          text_key: "identifier.field.email",
        },
      ],
    },
    from: "fields[0].props",
  },
  "zl-passkey": {
    context: {
      challenge: {
        method: "passkey",
        challenge_id: "c1",
      },
    },
    from: "challenge.props",
  },
  "zl-select": {
    context: {
      fields: [
        {
          name: "country",
          type: "select",
          text_key: "identifier.field.email",
          validation: {
            enum: ["de", "fr"],
          },
        },
      ],
    },
    from: "fields[0].props",
  },
  "zl-sso-providers": {
    context: {
      sso_providers: [
        {
          id: "google",
          name: "Google",
          template: "google",
        },
      ],
    },
    from: "sso_props",
  },
};

describe("registerZitadelAtomTag", () => {
  it("registers the tag under the atom name from the template tags", async () => {
    expect(ATOM_TAG).toBe("atom");

    const html = await engineWithAtomTag().parseAndRender('{% atom tag: "zl-alert" %}');

    expect(html.startsWith("<zl-alert")).toBe(true);
  });

  it("is listed in full for the template validator", () => {
    expect([...ATOM_NAMES].sort()).toEqual(manifestRegistry.map((manifest) => manifest.tag).sort());
  });

  it("keeps an attribute the sanitiser keeps on every element", async () => {
    const html = await engineWithAtomTag().parseAndRender('{% atom tag: "zl-alert", id: "a" %}');

    expect(html).toBe('<zl-alert id="a"></zl-alert>');
  });

  it("writes nothing for an atom it does not know", async () => {
    const html = await engineWithAtomTag().parseAndRender('{% atom tag: "zl-nope" %}');

    expect(html).toBe("");
  });

  it("warns with the unknown atom's name", async () => {
    const warnings: unknown[] = [];
    const warn = console.warn;
    console.warn = (message: unknown) => {
      warnings.push(message);
    };
    try {
      await engineWithAtomTag().parseAndRender('{% atom tag: "zl-nope" %}');
    } finally {
      console.warn = warn;
    }

    expect(warnings).toEqual(['[zitadel-login] {% atom %} does not know the atom "zl-nope"']);
  });

  it.each(manifestRegistry.map((manifest) => manifest.tag))(
    "draws the %s element from its prepared props",
    async (tag) => {
      const source = sources[tag];
      const engine = await createLiquidEngine({
        locale: en,
      });
      const prepared = prepareContext(engine, contextOf(source?.context ?? {}), en);
      const from = source ? `, from: ${source.from}` : "";

      const html = engine.parseAndRenderSync(`{% atom tag: "${tag}"${from} %}`, prepared);

      expect(html.startsWith(`<${tag}`)).toBe(true);
      expect(html.endsWith(`</${tag}>`)).toBe(true);
    },
  );
});
